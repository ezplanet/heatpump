// Copyright 2023 by mauro@ezplanet.org (Mauro Mozzarelli)
// All rights reserved.
//
// Redistribution and use in source and binary forms, with or without
// modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice,
// this list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice,
// this list of conditions and the following disclaimer in the documentation
// and/or other materials provided with the distribution.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
// AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
// IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
// ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE
// LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR
// CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF
// SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS
// INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN
// CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE)
// ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE
// POSSIBILITY OF SUCH DAMAGE.

package main

import (
	"io"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"heatpump/alerts"
	"heatpump/base"
	"heatpump/decoder"
	"heatpump/logger"
	"heatpump/mqtt"
	"heatpump/storage"
)

// Connects to the heatpump modbus service and then hands the connection to the decoder
// Retries the connection in case of error up to the defined timeout
func main() {
	err := logger.Init(base.LogLevel, base.LogFile)
	if err != nil {
		panic(err)
	}
	dbPath := os.Getenv("HEATPUMP_DB")
	if dbPath == "" {
		dbPath = "heatpump.sqlite3"
	}
	db, dbErr := storage.Open(dbPath)
	if dbErr != nil {
		logger.Log.Fatal().Err(dbErr).Msg("opening SQLite telemetry database")
	}
	// Independent workers keep all slow external I/O off the Modbus reader.
	dbWriter := storage.NewAsyncWriter(db, 512)
	mqttPublisher := mqtt.NewPublisher(512)
	decoder.SetStore(dbWriter)
	decoder.SetMQTTPublisher(mqttPublisher.Enqueue)
	stopAlerts := make(chan struct{})
	alertsDone := make(chan struct{})
	go func() { defer close(alertsDone); alerts.RunOutbox(db, alerts.ConfigFromEnv(), stopAlerts) }()
	cleanupStop := make(chan struct{})
	cleanupDone := make(chan struct{})
	logger.Log.Info().
		Int("full_raw_history_retention_days", base.FullRawHistoryRetentionDays).
		Int("older_running_interval_minutes", base.OlderRunningIntervalMinutes).
		Int("older_idle_interval_minutes", base.OlderIdleIntervalMinutes).
		Msg("database retention policy configured; first cleanup scheduled in 24 hours")
	go func() {
		defer close(cleanupDone)
		runDailyCleanup(cleanupStop, db, base.FullRawHistoryRetentionDays,
			base.OlderRunningIntervalMinutes, base.OlderIdleIntervalMinutes)
	}()
	defer func() {
		close(cleanupStop)
		<-cleanupDone               // never close SQLite while a cleanup transaction is running
		dbWriter.Close()            // drain all accepted database jobs first
		time.Sleep(6 * time.Second) // allow the outbox worker to observe final transitions
		close(stopAlerts)
		<-alertsDone
		mqttPublisher.Close()
		_ = db.Close()
	}()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	shutdown := make(chan struct{})
	var connMu sync.Mutex
	var activeConn net.Conn
	go func() {
		<-sigs
		logger.Log.Info().Msg("shutdown signal received")
		close(shutdown)
		connMu.Lock()
		if activeConn != nil {
			_ = activeConn.Close()
		}
		connMu.Unlock()
	}()
	var errorCount int = 0
	for {
		select {
		case <-shutdown:
			return
		default:
		}
		conn, err := net.DialTimeout("tcp", base.VitocalModbusTcp, 10*time.Second)
		if err != nil {
			select {
			case <-shutdown:
				return
			default:
			}
			errorCount++
			logger.Log.Error().Msgf("error: '%s' trying to connect to: '%s'\n", err.Error(), base.VitocalModbusTcp)
			if errorCount > base.ModbusConnectionTimeoutMinutes {
				logger.Log.Error().Msgf("failed to connect to %s for %d minutes\n", base.VitocalModbusTcp,
					base.ModbusConnectionTimeoutMinutes)
				break
			} else {
				select {
				case <-shutdown:
					break
				case <-time.After(60 * time.Second):
				}
				continue
			}
		}
		connMu.Lock()
		activeConn = conn
		connMu.Unlock()
		errorCount = 0
		logger.Log.Trace().Msg("now decoding data stream...")
		err = decoder.Decode(conn)
		if err == io.EOF {
			logger.Log.Info().Msgf("end of data from %s", base.VitocalModbusTcp)
			break
		} else {
			logger.Log.Error().Msgf("error: %s", err.Error())
		}
		conn.Close()
		connMu.Lock()
		activeConn = nil
		connMu.Unlock()
		select {
		case <-shutdown:
			return
		default:
		}
	}
}

// runDailyCleanup deliberately waits 24 hours before its first pass. It runs
// independently of the Modbus reader and exits after any in-flight cleanup finishes.
func runDailyCleanup(stop <-chan struct{}, store *storage.Store, retentionDays, runningMinutes, idleMinutes int) {
	timer := time.NewTimer(24 * time.Hour)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-timer.C:
			started := time.Now()
			stats, err := store.Cleanup(retentionDays, runningMinutes, idleMinutes, started)
			if err != nil {
				logger.Log.Error().Err(err).Msg("daily database retention cleanup failed")
			} else {
				logger.Log.Info().
					Time("cutoff_utc", stats.CutoffUTC).
					Int64("cycles_deleted", stats.CyclesDeleted).
					Int64("frames_deleted", stats.FramesDeleted).
					Int64("zero_error_samples_pruned", stats.ZeroErrorSamplesPruned).
					Int64("running_cycles_retained", stats.CyclesKeptRunning).
					Int64("idle_cycles_retained", stats.CyclesKeptIdle).
					Int("protected_error_windows", stats.ProtectedErrorWindows).
					Dur("duration", time.Since(started)).
					Msg("daily database retention cleanup completed")
			}
			timer.Reset(24 * time.Hour)
		}
	}
}
