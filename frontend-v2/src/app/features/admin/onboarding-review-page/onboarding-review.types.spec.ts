import { canApprove, canReject } from './onboarding-review.types';

describe('onboarding review actions', () => {
  it('offers both actions while a request waits for a decision', () => {
    for (const status of ['requested', 'pending_approval'] as const) {
      expect(canApprove(status)).toBe(true);
      expect(canReject(status)).toBe(true);
    }
  });

  it('offers neither once the request has moved on', () => {
    for (const status of ['queued', 'provisioning', 'ready', 'rejected'] as const) {
      expect(canApprove(status)).toBe(false);
      expect(canReject(status)).toBe(false);
    }
  });
});
