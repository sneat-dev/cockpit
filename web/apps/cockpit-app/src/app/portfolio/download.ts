import type { Proposal } from './decision';

export function downloadReview(change: Proposal) {
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(change, null, 2)], { type: 'application/json' }),
  );
  const a = document.createElement('a');
  a.href = url;
  a.download = 'portfolio-review.json';
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
