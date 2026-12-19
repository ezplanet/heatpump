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
