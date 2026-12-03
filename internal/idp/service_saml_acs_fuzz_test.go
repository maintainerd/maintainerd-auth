package idp

import (
	"sync"
	"testing"
)

// FuzzSAMLResponse (TST-019 case 5, TST-003 case 16): byte-level mutations of a
// valid, signed SP-initiated Response posted to the real ACS. HandleSAMLResponse
// must never panic, and whenever it accepts a mutated document it must resolve
// the subject the IdP signed, never one introduced by the mutation: the signed
// assertion's meaning cannot change while the signature still verifies.
func FuzzSAMLResponse(f *testing.F) {
	// op 0: overwrite one byte; op 1: insert data; op 2: delete len(data) bytes.
	f.Add(uint8(0), uint16(0), "x")
	f.Add(uint8(1), uint16(400), "<!---->")
	f.Add(uint8(1), uint16(900), `<saml:Assertion xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="_evil"/>`)
	f.Add(uint8(1), uint16(1200), "mallory@example.com")
	f.Add(uint8(2), uint16(600), "0123456789")
	f.Add(uint8(0), uint16(1500), "\x00")
	f.Add(uint8(1), uint16(10), `<!DOCTYPE r [<!ENTITY e "mallory">]>`)

	var (
		once   sync.Once
		signer *samlTestIdP
		valid  []byte
	)
	f.Fuzz(func(t *testing.T, op uint8, pos uint16, data string) {
		once.Do(func() {
			signer = newSAMLTestIdP(t)
			fx := newACSFixtureWithSigner(t, signer)
			valid = fx.signedResponse(t, fx.validOpts())
			fx.expectTxRollback()
			fx.requireAccepted(t, fx.post(t, valid), acsTestNameID) // the baseline must pass, or the target is vacuous
		})
		i := int(pos) % (len(valid) + 1)
		var doc []byte
		switch op % 3 {
		case 0:
			if data == "" {
				return
			}
			doc = append(append(append([]byte{}, valid[:min(i, len(valid)-1)]...), data[0]), valid[min(i, len(valid)-1)+1:]...)
		case 1:
			doc = append(append(append([]byte{}, valid[:i]...), data...), valid[i:]...)
		case 2:
			doc = append(append([]byte{}, valid[:i]...), valid[min(len(valid), i+len(data)):]...)
		}

		fx := newACSFixtureWithSigner(t, signer)
		fx.expectTxRollback()
		_ = fx.post(t, doc)
		for _, sub := range fx.lookups {
			if sub != acsTestNameID {
				t.Fatalf("mutated Response accepted with subject %q (signed subject %q)", sub, acsTestNameID)
			}
		}
	})
}
