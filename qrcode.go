package main

// qrcode.go — the signature you scan, not a signature you write by hand.
//
// There is no handwritten signature in this system. Instead, after
// a document is signed, we make a QR code — the same kind of code
// that is scanned at a supermarket till.
//
// Scan it with a phone camera and you see, in plain text:
//   which document it is, its version, its hash, who signed it,
//   when, and its status. Then the program checks that text against
//   the file and the chain. If the file was changed, or the signature
//   is fake, the check fails.
//
// In the real CBE system the QR code would open a verification page.
// Here it holds the verification text itself, so it works offline.

import (
	"fmt"

	"github.com/skip2/go-qrcode"
)

// VerificationText is what goes inside the QR code.
func VerificationText(d Document) string {
	return fmt.Sprintf(
		"CBE-FIRMA | Doc: %s v%d | File: %s | Hash: %s | Signer: %s | Status: %s | Signed at: %s | Signature: %s... | Verify: recompute SHA-256 of the file and compare it with this hash, then check the signature with the signer's public key.",
		d.ID, d.Version, d.File, d.Hash, d.Signer, d.Status, d.Timestamp, d.SignatureR)
}

// QRFileName is the PNG file made for one document version.
func QRFileName(id string, version int) string {
	return fmt.Sprintf("%s-v%d-qr.png", id, version)
}

// QRBytes returns the QR code as PNG bytes, for the web API.
func QRBytes(d Document) ([]byte, error) {
	return qrcode.Encode(VerificationText(d), qrcode.Medium, 256)
}

// MakeQRCode writes the QR code as a PNG file you can print or share.
func MakeQRCode(d Document) error {
	return qrcode.WriteFile(VerificationText(d), qrcode.Medium, 256, QRFileName(d.ID, d.Version))
}

// PrintQRCode draws the same QR code in the terminal with blocks,
// so you can see it right away without opening the PNG.
func PrintQRCode(d Document) error {
	qr, err := qrcode.New(VerificationText(d), qrcode.Medium)
	if err != nil {
		return err
	}
	fmt.Println("Scan this code — like a supermarket code — to verify the document:")
	for _, row := range qr.Bitmap() {
		for _, black := range row {
			if black {
				fmt.Print("██")
			} else {
				fmt.Print("  ")
			}
		}
		fmt.Println()
	}
	fmt.Println("Saved as:", QRFileName(d.ID, d.Version))
	return nil
}
