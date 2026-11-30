# docsign-mini

A tiny version of a document signature system, made to learn how it works.

## What it does

You upload a document. The program makes a fingerprint of it, called a hash, using SHA-256. The signer locks that fingerprint with their private key. The approver checks it and gives the final approval. Every step is written as a block in a small chain, so you can see the full history later.

There is no handwritten signature here. The signature is a QR code, like the code scanned at a supermarket. After signing, the program makes a QR code as a picture file, for example DOC-001-qr.png, and it also shows it in the terminal. Scan it with a phone and you see the document, its hash, who signed it, when it was signed, and its status. Then the program checks all of that against the file and the chain.

If anyone changes the file after it was signed, the fingerprint will not match any more, and the check will fail. That is the whole point.

## Hashing, PKI and the other needed parts

Hashing is SHA-256. It turns the exact file into a short fingerprint. Change one letter and you get a completely different fingerprint.

PKI is Public Key Infrastructure. Each person has a private key, which is secret, and a public key, which anyone can have. A certificate, an X.509 file, ties the public key to a real person. In this mini project each person makes their own certificate when you run the keys command. In the real bank system the certificates come from INSA, the national Root CA. The program checks the certificate before it trusts a signature: is it expired, and does it match the public key?

A timestamp is also added when a document is signed. It records when the signing happened, and the chain is a second witness to that time. In the real system a trusted Timestamp Authority signs the time, so no one can fake it by changing their computer clock.

The chain is a small blockchain. Each block holds one event, and each block points to the block before it. Change an old block and every block after it breaks.

## What it is not

This is not Hyperledger Fabric, and it is not the real bank system. Fabric is a big network with many computers, real identities, and strict rules. This mini project is one small program that shows the same ideas in a simple way, so you can see them work.

The file itself is never put on the chain. Only its hash is stored there.

## How to see the demo

There are two ways to see it.

**1. In your browser, on GitHub Pages.** Open the Pages link for this repo. The page in index.html runs the same story in your browser, in 4 simple steps: 1. Upload a real document — a PDF, a photo, or a Word file — and see it on the page. 2. Sign it. 3. Approve it. 4. Done — one result card shows the document with a green APPROVED stamp, its QR code at the top, a download link, and one Verify button. No Go needed for this one. Your file stays in your browser tab.

**2. With the backend, on Render.** The backend is the Go server in server.go. Render reads render.yaml and runs it. Then the same page is served by the backend, and your uploaded file is stored on the backend (under data/uploads/), so you can open the approved document again later from the list of your documents. You can also use the API: POST /api/documents/upload with a file, GET /api/documents/DOC-001/file to view it back, and the other /api routes. To run the backend on your own computer instead, use:

```
go run . serve
```

Then open http://localhost:8080 in your browser.

## How to run it on your computer

You need Go on your computer. Then open a terminal in this folder.

Run the whole story in one go:

```
go run . demo
```

Or do it step by step:

```
go run . keys
go run . upload sample.txt
go run . sign DOC-001 signer
go run . approve DOC-001 approver
go run . verify DOC-001
go run . history DOC-001
go run . qr DOC-001
```

The qr command shows the QR-code signature again, so you can scan it any time. The picture file, DOC-001-qr.png, is made in this folder when you sign.

To see what happens when a file is changed, edit sample.txt after you sign it, then run the verify command again. It will fail, and it will tell you why.

## The three people

Maker uploads the document. Signer signs it. Approver approves it. A document cannot be approved before it is signed, and a rejected document cannot be approved later. If it is rejected, you fix it and upload a new version.

## Files

The code is in small files, each with one job. The chain is saved in data/ledger.json, in plain text, so you can open it and read it. Your private keys are in the keys folder. Keep them secret. Never share a private key, and never put one on the chain.

## Tests

Run the tests with:

```
go test ./...
```

They check that a changed file gives a different hash, that a real signature passes and a wrong one fails, that approval must come after signing, and that changing an old block breaks the chain.
