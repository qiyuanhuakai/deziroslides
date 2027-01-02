# External Go consumer

Run `go run scripts/check-client.go` from the DeziroSlides repository root. The check builds this module outside the repository from a private, temporary file proxy using a fresh module cache. It exercises the target v0.5.0 API before publication. No replace directive or desktop setup is required.

- `memory` opens the same data package from a byte slice and an embedded resource.
- `generate` explicitly approves one generator and invokes the bounded worker in a separate process.
- `static` registers a trusted Go provider on one engine.
- `replay` reads the independent result on stdin and checks forward and reverse playback with just Core.

The sample input and package sources live in the sibling `extensions` folder. The harness prepares its own copy of the fixture and removes it before starting replay.
