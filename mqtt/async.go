//BSD 2-Clause License
//
//Copyright (c) 2026, Mauro Mozzarelli
//
//Redistribution and use in source and binary forms, with or without
//modification, are permitted provided that the following conditions are met:
//
//1. Redistributions of source code must retain the above copyright notice, this
//list of conditions and the following disclaimer.
//
//2. Redistributions in binary form must reproduce the above copyright notice,
//this list of conditions and the following disclaimer in the documentation
//and/or other materials provided with the distribution.
//
//THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
//AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
//IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
//DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
//FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
//DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
//SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
//CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
//OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
//OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

package mqtt

import (
	"fmt"
	"log"
	"time"
)

type Publisher struct {
	queue chan publishJob
	done  chan struct{}
}
type publishJob struct {
	topic   string
	retain  bool
	payload string
}

func NewPublisher(capacity int) *Publisher {
	if capacity < 1 {
		capacity = 512
	}
	p := &Publisher{queue: make(chan publishJob, capacity), done: make(chan struct{})}
	go p.run()
	return p
}
func (p *Publisher) Enqueue(topic string, retain bool, payload string) error {
	select {
	case p.queue <- publishJob{topic, retain, payload}:
		return nil
	default:
		return fmt.Errorf("MQTT queue full (%d pending)", len(p.queue))
	}
}
func (p *Publisher) run() {
	defer close(p.done)
	for j := range p.queue {
		var err error
		for attempt := 0; attempt < 5; attempt++ {
			err = Publish(j.topic, j.retain, j.payload)
			if err == nil {
				break
			}
			log.Printf("MQTT publish attempt %d failed: %v", attempt+1, err)
			time.Sleep(time.Duration(attempt+1) * time.Second)
		}
		if err != nil {
			log.Printf("MQTT message abandoned after retries: %v", err)
		}
	}
}
func (p *Publisher) Close() { close(p.queue); <-p.done }
