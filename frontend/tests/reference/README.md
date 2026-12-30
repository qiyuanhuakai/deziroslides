# RC.3 playback reference

This directory contains the retired TypeScript evaluator and its test adapters. It exists to compare the new Go/WASM player with the previous release on the same public documents. Keep new animation features and fixes in `internal/engine`. The Vite build rejects imports of this reference in production bundles.

`shared-core.test.ts` compares semantic content, layer order, paths, camera projection and pane clocks at multiple times. For intentional fixes such as causal particle replay, use explicit expected values and invariant tests in the shared core, the native editor and the offline player. Historical output can contain the bug under test.
