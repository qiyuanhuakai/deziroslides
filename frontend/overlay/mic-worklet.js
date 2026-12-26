// The requested AudioContext is mono 16 kHz. No monitoring on the speakers.
class Recorder extends AudioWorkletProcessor {
  process(input) {
    const values = input[0]?.[0];
    if (values?.length) this.port.postMessage(values);
    return true;
  }
}
registerProcessor("dzs-capture", Recorder);
