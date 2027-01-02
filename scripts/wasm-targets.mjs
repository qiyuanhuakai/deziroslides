// Keep production builds and their dependency checks on the same targets.
// Both players call the same Go program. The exported host can omit loading
// a source archive, since its public plan has already been compiled.
export const players = [
  { name: "dzs-player", main: "./cmd/dzs-player-wasm", flags: [] },
  {
    name: "dzs-compiled",
    main: "./cmd/dzs-player-wasm",
    flags: ["-tags", "dzs_compiled"],
  },
  {
    name: "dzs-lua-worker",
    main: "./cmd/dzs-lua-worker",
    flags: ["-tags", "purego,moeluanojit"],
  },
];
