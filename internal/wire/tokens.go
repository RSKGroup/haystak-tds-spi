// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

const (
	tokenReturnValue  = 0xAC
	tokenReturnStatus = 0x79
	cmdExecute        = 224
)

const (
	tokenError      = 0xAA
	tokenInfo       = 0xAB
	tokenLoginAck   = 0xAD
	tokenEnvChange  = 0xE3
	tokenDone       = 0xFD
	tokenDoneProc   = 0xFE
	tokenDoneInProc = 0xFF
)

const (
	DoneFinal uint16 = 0x0000
	DoneMore  uint16 = 0x0001
	DoneCount uint16 = 0x0010
)

const (
	envDatabase     = 1
	envPacketSize   = 4
	envSQLCollation = 7
	envResetAck     = 18
)

// defaultCollation is SQL_Latin1_General_CP1_CI_AS; sent at login so clients can encode string RPC params.
var defaultCollation = []byte{0x09, 0x04, 0xD0, 0x00, 0x34}

// LOGINACK TDS 7.4: the bytes real SQL Server sends; go-mssqldb reads them big-endian as verTDS74 (0x74000004).
var tdsVersion74 = [4]byte{0x74, 0x00, 0x00, 0x04}

// LOGINACK server build 16.0.1000 (SQL 2022); 0.0.0.0 makes ODBC Driver 18 reject as "SQL 2000 or earlier".
var progVersion = [4]byte{0x10, 0x00, 0x03, 0xE8}

type Token struct {
	Type byte
	Data []byte
}

// BuildLoginResponse assembles the server's login-acceptance token stream:
// ENVCHANGE(database) + ENVCHANGE(packet size) + LOGINACK + DONE(final).
func BuildLoginResponse(serverName, database string) []byte {
	var b []byte
	b = append(b, envChange(envDatabase, database, "")...)
	b = append(b, envChangeCollation()...)
	b = append(b, envChange(envPacketSize, "4096", "4096")...)
	b = append(b, loginAck(serverName)...)
	b = append(b, done(DoneFinal, 0, 0)...)
	return b
}

// envChangeCollation is the ENVCHANGE(SQL collation) token; its value is binary, not a UCS-2 string.
func envChangeCollation() []byte {
	data := []byte{envSQLCollation}
	data = append(data, byte(len(defaultCollation))) // new value: 5-byte collation
	data = append(data, defaultCollation...)
	data = append(data, 0x00) // old value: empty B_VARCHAR
	return mkToken(tokenEnvChange, data)
}

func loginAck(serverName string) []byte {
	var data []byte
	data = append(data, 0x01)
	data = append(data, tdsVersion74[:]...)
	data = append(data, bVarchar(serverName)...)
	data = append(data, progVersion[:]...)
	return mkToken(tokenLoginAck, data)
}

func envChange(envType byte, newVal, oldVal string) []byte {
	var data []byte
	data = append(data, envType)
	data = append(data, bVarchar(newVal)...)
	data = append(data, bVarchar(oldVal)...)
	return mkToken(tokenEnvChange, data)
}

func done(status, curCmd uint16, rowCount uint64) []byte {
	out := make([]byte, 13)
	out[0] = tokenDone
	binary.LittleEndian.PutUint16(out[1:3], status)
	binary.LittleEndian.PutUint16(out[3:5], curCmd)
	binary.LittleEndian.PutUint64(out[5:13], rowCount)
	return out
}

// ReturnStatus is the RETURNSTATUS token, the integer a procedure returns.
func ReturnStatus(n int32) []byte {
	return binary.LittleEndian.AppendUint32([]byte{tokenReturnStatus}, uint32(n))
}

// ReturnIntValue is the RETURNVALUE token of an int output parameter, NULL when v is nil.
func ReturnIntValue(name string, v *int32) []byte {
	out := binary.LittleEndian.AppendUint16([]byte{tokenReturnValue}, 0) // ordinal
	out = append(out, bVarchar(name)...)
	out = append(out, 0x01)             // the parameter is an output
	out = append(out, 0, 0, 0, 0, 0, 0) // user type, flags
	out = append(out, typeINTN, 4)      // type and width
	if v == nil {
		return append(out, 0)
	}
	out = append(out, 4)
	return binary.LittleEndian.AppendUint32(out, uint32(*v))
}

// DoneProc is the DONEPROC token that ends a call of a procedure.
func DoneProc(status uint16) []byte {
	out := done(status, cmdExecute, 0)
	out[0] = tokenDoneProc
	return out
}

// InRPCBatch marks the DONEPROC that ends resp as one of an RPC batch that goes on, as SQL Server does for each call but the last.
func InRPCBatch(resp []byte) []byte {
	if len(resp) >= 13 && resp[len(resp)-13] == tokenDoneProc {
		resp[len(resp)-12] |= 0x81
	}
	return resp
}

// EndInProc makes the DONE that ends resp the DONEINPROC of a statement inside a procedure; a response that does not end with a DONE is as it was.
func EndInProc(resp []byte) []byte {
	if len(resp) >= 13 && resp[len(resp)-13] == tokenDone {
		resp[len(resp)-13] = tokenDoneInProc
	}
	return resp
}

// EmptyDone is a standalone DONE(final) response for a command with no result set.
func EmptyDone() []byte { return done(DoneFinal, 0, 0) }

// CancelDone ends a statement the client canceled, as a DONE with the error bit and no message.
func CancelDone() []byte { return done(0x0002, 0, 0) }

// AttentionAck acknowledges a client ATTENTION (cancel) with a DONE carrying the attention status bit.
func AttentionAck() []byte { return done(0x0020, 0, 0) }

// DoneWithCount is the DONE(final, count) response to a write/DDL with rows-affected set.
func DoneWithCount(n uint64) []byte { return done(DoneFinal|DoneCount, 0, n) }

// EnvChangeDatabase is the ENVCHANGE(database) token, to lead a response after USE changes the db.
func EnvChangeDatabase(db string) []byte { return envChange(envDatabase, db, "") }

// EnvChangeResetAck is the ENVCHANGE token that tells the client its reset-connection request was done; it leads the response of the message that carried the bit.
func EnvChangeResetAck() []byte { return envChange(envResetAck, "", "") }

// DatabaseChange is the standalone USE response: ENVCHANGE(database) + DONE(final).
func DatabaseChange(db string) []byte { return append(EnvChangeDatabase(db), done(DoneFinal, 0, 0)...) }

func mkToken(typ byte, data []byte) []byte {
	out := make([]byte, 3, 3+len(data))
	out[0] = typ
	binary.LittleEndian.PutUint16(out[1:3], uint16(len(data)))
	return append(out, data...)
}

func bVarchar(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 1+len(u)*2)
	out[0] = byte(len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(out[1+i*2:], c)
	}
	return out
}

// ParseTokens walks a response token stream (the length-prefixed tokens we emit + DONE).
func ParseTokens(b []byte) ([]Token, error) {
	var toks []Token
	i := 0
	for i < len(b) {
		typ := b[i]
		i++
		switch typ {
		case tokenDone, tokenDoneProc, tokenDoneInProc:
			if i+12 > len(b) {
				return nil, fmt.Errorf("wire: token: truncated DONE")
			}
			toks = append(toks, Token{typ, b[i : i+12]})
			i += 12
		case tokenLoginAck, tokenEnvChange, tokenInfo, tokenError:
			if i+2 > len(b) {
				return nil, fmt.Errorf("wire: token: truncated length")
			}
			n := int(binary.LittleEndian.Uint16(b[i : i+2]))
			i += 2
			if i+n > len(b) {
				return nil, fmt.Errorf("wire: token: truncated body")
			}
			toks = append(toks, Token{typ, b[i : i+n]})
			i += n
		default:
			return nil, fmt.Errorf("wire: token: unknown token 0x%02X", typ)
		}
	}
	return toks, nil
}
