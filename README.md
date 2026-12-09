# CBE Firma prototype

A working demo of the CBE Firma document signature system, from the CBE Firma deck. You upload a PDF, a signer signs it, an approver approves it, and anyone can check it afterwards. Nothing is handwritten — the signature is a QR code, like the code scanned at a supermarket.

## What it does

A maker uploads a PDF. The program makes a fingerprint of it, called a hash, using SHA-256. The signer locks that fingerprint with their private key. The approver checks it and gives the final approval. Every step is written as a block in a small chain, so you can see the full history later. If anyone changes the file after it was signed, the fingerprint will not match any more, and the check will fail.

There are four people, each with their own account. A maker uploads. A signer signs. An approver approves or rejects, with a reason. A verifier only reads and checks. Only a signer may sign, and only an approver may approve. A document goes Uploaded, then Signed, then Approved — or Rejected. A rejected document can never be approved later. A corrected document is uploaded as a new version, and the old version is never changed.

The PDF itself is never put on the ledger. Only its fingerprint and the event are recorded: document ID, version, hash, signer reference, time, event and status.

## What it is not

This prototype uses a small hash-linked ledger in one file. It is not a real Hyperledger Fabric network. Fabric is a candidate for evaluation and comes later, with real peers, a real ordering service and a real Certificate Authority. The certificates here are self-signed for the demo. In the real system the CA would be the bank's own CA, and Legal must confirm whether a Fabric CA certificate is enough.

## How to run it

You need Go on your computer. Then open a terminal in this folder.

Run the whole story in one go:

go run . demo

Or start the web page and use it in your browser:

go run . serve

Then open http://localhost:8080 in your browser.

Log in with one of the demo accounts. Maker is maker with password maker123. Signer is signer with signer123. Approver is approver with approver123. Verifier is verifier with verifier123. These are demo passwords only. Change them before any real use.

To try it by hand, first make keys, then upload the sample PDF, sign it, approve it and check it. The commands are: go run . keys, go run . upload sample.pdf, go run . sign DOC-001 signer, go run . approve DOC-001 approver, go run . verify DOC-001, go run . history DOC-001, go run . qr DOC-001, go run . list.

To see what happens when a file is changed, edit the PDF under data/uploads after you sign it, then run the verify command again. It will fail, and it will tell you why.

## Files

The code is in small files, each with one job. The rules live in rules.go — that file plays the part of the chaincode. The chain is saved in data/ledger.json, in plain text, so you can open it and read it. Your private keys are in the keys folder. Keep them secret. Never share a private key, and never put one on the ledger.

## Tests

Run the tests with:

go test ./...

They check that a changed file gives a different hash, that a real signature passes and a wrong one fails, that approval must come after signing, that the wrong role cannot sign or approve, that rejection blocks later approval, that changing an old block breaks the chain, and that a changed file fails verification.
