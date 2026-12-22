import { isReadyToOpen, isRetryableStatus, readinessTone } from './store.types';

describe('isReadyToOpen', () => {
  it('needs both a ready ui_state and a store id', () => {
    expect(isReadyToOpen({ store_id: 'store-1' }, 'ready')).toBe(true);
    expect(isReadyToOpen({}, 'ready')).toBe(false);
  });

  it.each(['pending', 'provisioning', 'blocked', 'failed', undefined] as const)(
    'keeps a store closed while ui_state is %s',
    (uiState) => {
      expect(isReadyToOpen({ store_id: 'store-1' }, uiState)).toBe(false);
    },
  );
});

describe('readinessTone', () => {
  it('does not show success when the request is ready but its runtime is not', () => {
    expect(readinessTone('ready', 'blocked')).toBe('warning');
    expect(readinessTone('ready', 'failed')).toBe('danger');
  });

  it('falls back to the request status until readiness has loaded', () => {
    expect(readinessTone('failed', undefined)).toBe('danger');
  });
});

describe('isRetryableStatus', () => {
  it.each([
    ['failed', true],
    ['failed_retryable', true],
    ['pending_platform_setup', true],
    ['failed_non_retryable', false],
    ['provisioning', false],
    ['rejected', false],
  ] as const)('%s -> %s', (status, expected) => {
    expect(isRetryableStatus(status)).toBe(expected);
  });
});
