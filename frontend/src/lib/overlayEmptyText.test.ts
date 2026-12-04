import { describe, expect, it, vi } from 'vitest';
import { createClient } from '../api/client';
import { MockBackend } from '../api/mock';
import { AppStore } from './store.svelte';

describe('empty overlay text survives save and reopen', () => {
  it('stores "" through the store and mock, reopens as "", reset restores the default', async () => {
    vi.useFakeTimers();
    const mock = new MockBackend();
    const store = new AppStore(createClient(mock));
    await store.init();
    expect(store.settings!.overlay_style).toMatchObject({ idle_text: 'IDLE', run_text: 'RUN' });
    store.setOverlayStyle({ idle_text: '', run_text: '' });
    await vi.advanceTimersByTimeAsync(300);
    expect(store.settings!.overlay_style).toMatchObject({ idle_text: '', run_text: '' });
    const reopened = new AppStore(createClient(mock));
    await reopened.init();
    expect(reopened.settings!.overlay_style).toMatchObject({ idle_text: '', run_text: '' });
    await mock.call('overlay.resetStyle', undefined);
    const again = new AppStore(createClient(mock));
    await again.init();
    expect(again.settings!.overlay_style).toMatchObject({ idle_text: 'IDLE', run_text: 'RUN' });
    vi.useRealTimers();
  });
});
