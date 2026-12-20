import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach, vi } from 'vitest';

// Canned envelopes carry Bangkok times; the Dashboard shows them in the Mac's zone.
process.env.TZ = 'Asia/Bangkok';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
