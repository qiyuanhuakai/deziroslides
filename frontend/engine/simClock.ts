// d3-force registers a frame before its caller can stop the simulation.
// Layout explicitly stops it and ticks synchronously, so never queue a task.
export const setTimeout = () => 0;
export const setInterval = setTimeout;
export const clearTimeout = () => {};
export const clearInterval = clearTimeout;
