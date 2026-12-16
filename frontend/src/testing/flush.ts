/**
 * Flushes the full microtask queue (including promise chains created while
 * draining) while staying independent from Vitest fake timers. A MessageChannel
 * macrotask runs only after all queued microtasks finish.
 */
export function flushMicrotasks(): Promise<void> {
  return new Promise((resolve) => {
    const channel = new MessageChannel();
    channel.port1.onmessage = () => {
      channel.port1.close();
      resolve();
    };
    channel.port2.postMessage(undefined);
  });
}
