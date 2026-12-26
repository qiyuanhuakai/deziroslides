import source from "./mic-worklet.js?raw";
import { Bridge } from "../generated";
import type { State } from "./protocol";

// Separate the microphone clock from UI paints. Hold samples locally until
// the presentation confirms the start, and never send level-test samples.
export class Microphone {
  private stream?: MediaStream;
  private context?: AudioContext;
  private source?: MediaStreamAudioSourceNode;
  private node?: AudioWorkletNode | ScriptProcessorNode;
  private recording = false;
  private pcm = new Int16Array(1024);
  private count = 0;
  private sent = 0;
  private pending: Promise<void> = Promise.resolve();
  private backlog = 0;
  private stopped = false;
  private blocked = false;
  constructor(
    private session: string,
    private level: (v: number) => void,
    private issue: (code: string) => void,
  ) {}
  async open(id: string) {
    await Bridge.recordingControl(this.session, "arm", false);
    try {
      if (!navigator.mediaDevices?.getUserMedia)
        throw new Error("MIC_UNAVAILABLE");
      const stream = (this.stream = await navigator.mediaDevices.getUserMedia({
        audio: { channelCount: 1, ...(id ? { deviceId: { exact: id } } : {}) },
        video: false,
      }));
      if (this.stopped) {
        stream.getTracks().forEach((track) => track.stop());
        throw new Error("MIC_UNAVAILABLE");
      }
      stream.getAudioTracks()[0].onended = () => this.lost("MIC_DISCONNECTED");
      const ctx = (this.context = new AudioContext({ sampleRate: 16000 }));
      if (ctx.sampleRate !== 16000) throw new Error("MIC_UNAVAILABLE");
      await ctx.resume();
      this.source = ctx.createMediaStreamSource(stream);
      const url = URL.createObjectURL(
        new Blob([source], { type: "text/javascript" }),
      );
      try {
        await ctx.audioWorklet.addModule(url);
        const node = new AudioWorkletNode(ctx, "dzs-capture", {
          numberOfInputs: 1,
          numberOfOutputs: 1,
          outputChannelCount: [1],
        });
        node.port.onmessage = (e) => this.block(e.data);
        node.onprocessorerror = () => this.lost("MIC_DISCONNECTED");
        this.node = node;
      } catch {
        // Some embedded WebKit versions lack worklets on local origins.
        const node = ctx.createScriptProcessor(1024, 1, 1);
        node.onaudioprocess = (e) =>
          this.block(e.inputBuffer.getChannelData(0));
        this.node = node;
      } finally {
        URL.revokeObjectURL(url);
      }
      const muted = ctx.createGain();
      muted.gain.value = 0;
      this.source.connect(this.node).connect(muted).connect(ctx.destination);
    } catch (e) {
      this.close();
      throw new Error(
        e instanceof DOMException &&
          ["NotAllowedError", "SecurityError"].includes(e.name)
          ? "MIC_DENIED"
          : "MIC_UNAVAILABLE",
      );
    } finally {
      await Bridge.recordingControl(this.session, "disarm", false).catch(
        () => {},
      );
    }
  }
  private block(raw: Float32Array) {
    if (this.stopped || this.blocked) return;
    let peak = 0;
    for (const v of raw) {
      peak = Math.max(peak, Math.abs(v));
      if (!this.recording) continue;
      this.pcm[this.count++] = Math.round(Math.max(-1, Math.min(1, v)) * 32767);
      if (this.count === this.pcm.length) this.flush();
    }
    this.level(peak);
  }
  private flush() {
    if (this.count === 0 || this.stopped) return;
    if (this.backlog >= 96) {
      this.count = 0;
      this.lost("MIC_DISCONNECTED");
      return;
    }
    const bytes = new Uint8Array(this.pcm.buffer, 0, this.count * 2);
    const data = btoa(String.fromCharCode(...bytes));
    const at = this.sent;
    this.sent += this.count;
    this.count = 0;
    this.backlog++;
    this.pending = this.pending
      .then(() => Bridge.voiceChunk(this.session, at, data))
      .catch((e) => {
        if (!this.stopped)
          this.lost(
            String(e).includes("VOICE_LENGTH")
              ? "VOICE_LENGTH"
              : "MIC_DISCONNECTED",
          );
      })
      .finally(() => {
        this.backlog--;
      });
  }
  private lost(code: string) {
    if (this.stopped) return;
    this.close();
    this.issue(code);
  }
  async resume(ms: number) {
    if (this.stopped) return;
    this.sent = Math.max(this.sent, Math.round(ms * 16));
    this.recording = true;
    this.blocked = false;
    this.stream?.getTracks().forEach((x) => (x.enabled = true));
    if (this.context?.state === "suspended") await this.context.resume();
  }
  async pause() {
    if (this.blocked) return this.pending;
    this.blocked = true;
    this.recording = false;
    this.stream?.getTracks().forEach((x) => (x.enabled = false));
    this.flush();
    await Promise.all([this.pending, this.context?.suspend().catch(() => {})]);
  }
  close() {
    this.stopped = true;
    this.stream?.getTracks().forEach((x) => x.stop());
    this.source?.disconnect();
    this.node?.disconnect();
    if (this.context?.state !== "closed")
      void this.context?.close().catch(() => {});
    this.level(0);
  }
}

// The replay clock is authoritative. Schedule ahead on Web Audio, restart
// at the requested sample after a seek, and tear down on pause or close.
export class ReplayAudio {
  private readonly ctx = new AudioContext();
  private buffers = new Map<number, Promise<AudioBuffer>>();
  private sources = new Map<number, AudioBufferSourceNode>();
  private origin?: number;
  private token = 0;
  private request(second: number) {
    if (!this.buffers.has(second)) {
      this.buffers.set(
        second,
        Bridge.replaySound(this.session, second).then((raw) => {
          const bytes = Uint8Array.from(atob(raw), (v) => v.charCodeAt(0));
          const samples = new Int16Array(bytes.buffer);
          const b = this.ctx.createBuffer(
            1,
            Math.max(1, samples.length),
            16000,
          );
          const dst = b.getChannelData(0);
          for (let i = 0; i < samples.length; i++) dst[i] = samples[i] / 32768;
          return b;
        }),
      );
    }
    return this.buffers.get(second)!;
  }
  constructor(
    private session: string,
    private durationMs: number,
    private fail: () => void,
  ) {}
  async ready() {
    await this.request(0);
    if (this.ctx.state !== "running") {
      void this.ctx.resume().catch(() => {});
      await new Promise((resolve) => setTimeout(resolve, 90));
    }
    return this.ctx.state === "running";
  }
  private reset() {
    this.token++;
    this.origin = undefined;
    for (const src of this.sources.values()) {
      if (src.buffer) src.stop();
      src.disconnect();
    }
    this.sources.clear();
  }
  sync(s: State, offset: number) {
    if (!s.timer.running) {
      if (this.origin !== undefined) this.reset();
      return;
    }
    const cursor =
      (s.timer.valueMs + Math.max(0, performance.now() + offset - s.sentAt)) /
      1000;
    const now = this.ctx.currentTime,
      origin = now - cursor;
    if (this.origin === undefined || Math.abs(origin - this.origin) > 0.11) {
      this.reset();
      this.origin = origin;
    }
    const token = this.token,
      begin = Math.floor(cursor),
      start = this.origin;
    for (const i of this.buffers.keys())
      if (i < begin - 1 || i > begin + 2) this.buffers.delete(i);
    for (let i = begin; i <= begin + 1 && i * 1000 < this.durationMs; i++) {
      if (this.sources.has(i)) continue;
      const src = this.ctx.createBufferSource();
      this.sources.set(i, src);
      src.onended = () => {
        src.disconnect();
        if (this.sources.get(i) === src) this.sources.delete(i);
      };
      this.request(i)
        .then((buf) => {
          if (token !== this.token) return;
          const at = start + i,
            delta = Math.max(0, this.ctx.currentTime - at);
          if (delta >= buf.duration) return;
          src.buffer = buf;
          src.connect(this.ctx.destination);
          src.start(Math.max(at, this.ctx.currentTime), delta);
        })
        .catch(() => {
          if (token === this.token) this.fail();
        });
    }
  }
  close() {
    this.reset();
    void this.ctx.close().catch(() => {});
  }
}
