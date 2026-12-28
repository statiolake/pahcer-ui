/** ui とのやり取り。要求には id を付け、答えを約束として返す。 */
import type { Act, FromPage, ToPage } from '../shared/messages';

const waiting = new Map<number, { resolve(body: unknown): void; reject(error: Error): void }>();
let nextId = 1;

export function tell(message: FromPage): void {
  devhub.post(message);
}

function ask<T>(make: (id: number) => FromPage): Promise<T> {
  const id = nextId++;
  return new Promise<T>((resolve, reject) => {
    waiting.set(id, { resolve: (body) => resolve(body as T), reject });
    tell(make(id));
  });
}

export function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  return ask((id) => ({ type: 'request', id, method, path, body }));
}

export function act<T = null>(action: Act): Promise<T> {
  return ask((id) => ({ type: 'act', id, act: action }));
}

export function listen(handle: (message: Exclude<ToPage, { type: 'answer' }>) => void): () => void {
  const subscription = devhub.onMessage((raw) => {
    const message = raw as ToPage;
    if (message.type !== 'answer') {
      handle(message);
      return;
    }
    const one = waiting.get(message.id);
    waiting.delete(message.id);
    if (message.ok) {
      one?.resolve(message.body);
    } else {
      one?.reject(new Error(message.error));
    }
  });
  return () => subscription.dispose();
}
