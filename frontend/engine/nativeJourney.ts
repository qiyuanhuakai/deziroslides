import { Journey } from "./journey";

// Go embeds this trusted module at build time. Document values go through
// JSON.parse, never through the program compiler or a Go object wrapper.
export function bind(spec: string) {
  const { plan, keep } = JSON.parse(spec);
  const leader = new Journey(plan, keep);
  return (state: string, input: string) =>
    JSON.stringify(leader.run(JSON.parse(state), JSON.parse(input)));
}
