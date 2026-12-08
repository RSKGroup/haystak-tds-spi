// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"encoding/binary"
	"unicode/utf16"
)

// PacketTransactionManager is the request a driver sends to begin, save, commit or roll back a transaction without a batch.
const PacketTransactionManager PacketType = 0x0E

// The request types of a transaction manager message.
const (
	TMBegin    uint16 = 5
	TMCommit   uint16 = 7
	TMRollback uint16 = 8
	TMSave     uint16 = 9
)

// The command SQL Server puts in the DONE of each transaction statement.
const (
	CmdRollback uint16 = 210
	CmdBegin    uint16 = 212
	CmdCommit   uint16 = 213
	CmdSave     uint16 = 214
	CmdTM       uint16 = 253
)

const (
	envBeginTran    = 8
	envCommitTran   = 9
	envRollbackTran = 10
)

// TMRequest is a transaction manager request: its type, the name it gives (a savepoint or the transaction) and the isolation level of a begin.
type TMRequest struct {
	Type      uint16
	Name      string
	Isolation byte
}

// DecodeTMRequest reads a transaction manager payload: the headers, the request type and, for each, its name.
func DecodeTMRequest(payload []byte) (TMRequest, bool) {
	if len(payload) < 4 {
		return TMRequest{}, false
	}
	total := int(binary.LittleEndian.Uint32(payload[0:4]))
	if total < 4 || total > len(payload) {
		return TMRequest{}, false
	}
	body := payload[total:]
	if len(body) < 2 {
		return TMRequest{}, false
	}
	r := TMRequest{Type: binary.LittleEndian.Uint16(body[0:2])}
	body = body[2:]
	if r.Type == TMBegin {
		if len(body) < 1 {
			return TMRequest{}, false
		}
		r.Isolation, body = body[0], body[1:]
	}
	if len(body) >= 1 {
		n := int(body[0])
		if len(body) < 1+2*n {
			return TMRequest{}, false
		}
		u := make([]uint16, n)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(body[1+2*i:])
		}
		r.Name = string(utf16.Decode(u))
	}
	return r, true
}

// TxDescriptor is the 8 bytes a client keeps for the transaction: the number of the transaction in its low half.
func TxDescriptor(n uint64) [8]byte {
	var d [8]byte
	binary.LittleEndian.PutUint32(d[0:4], uint32(n))
	binary.LittleEndian.PutUint32(d[4:8], 0x35)
	return d
}

func envChangeBytes(envType byte, newVal, oldVal []byte) []byte {
	data := []byte{envType, byte(len(newVal))}
	data = append(data, newVal...)
	data = append(data, byte(len(oldVal)))
	data = append(data, oldVal...)
	return mkToken(tokenEnvChange, data)
}

// EnvChangeBeginTran tells the client a transaction began and what to call it in its next messages.
func EnvChangeBeginTran(d [8]byte) []byte { return envChangeBytes(envBeginTran, d[:], nil) }

// EnvChangeCommitTran tells the client the transaction it knew as d is over, kept.
func EnvChangeCommitTran(d [8]byte) []byte { return envChangeBytes(envCommitTran, nil, d[:]) }

// EnvChangeRollbackTran tells the client the transaction it knew as d is over, undone.
func EnvChangeRollbackTran(d [8]byte) []byte { return envChangeBytes(envRollbackTran, nil, d[:]) }

// DoneCommand is the DONE of a statement that answers no rows, with the command SQL Server names it by.
func DoneCommand(cmd uint16, more bool) []byte { return done(doneStatus(more), cmd, 0) }
