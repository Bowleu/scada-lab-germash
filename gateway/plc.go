package main

import (
	"fmt"
	"time"

	"github.com/simonvetter/modbus"
)

type PLC struct {
	url    string
	client *modbus.ModbusClient
}

func NewPLC(url string) *PLC {
	return &PLC{url: url}
}

func (p *PLC) connect() error {
	if p.client != nil {
		return nil
	}

	client, err := modbus.NewClient(&modbus.ClientConfiguration{
		URL:     p.url,
		Timeout: time.Second,
	})
	if err != nil {
		return err
	}
	if err := client.Open(); err != nil {
		return err
	}
	p.client = client
	return nil
}

func (p *PLC) reset() {
	if p.client != nil {
		p.client.Close()
		p.client = nil
	}
}

func (p *PLC) Read(t *Tag) (float64, error) {
	if err := p.connect(); err != nil {
		return 0, err
	}

	var raw uint16
	var bit bool
	var err error
	switch t.RegType {
	case "input":
		raw, err = p.client.ReadRegister(t.Address, modbus.INPUT_REGISTER)
	case "holding":
		raw, err = p.client.ReadRegister(t.Address, modbus.HOLDING_REGISTER)
	case "coil":
		bit, err = p.client.ReadCoil(t.Address)
	case "discrete":
		bit, err = p.client.ReadDiscreteInput(t.Address)
	default:
		return 0, fmt.Errorf("неизвестный тип регистра %q", t.RegType)
	}
	if err != nil {
		p.reset()
		return 0, err
	}
	if bit {
		raw = 1
	}
	return float64(int16(raw)) * t.Scale, nil
}
