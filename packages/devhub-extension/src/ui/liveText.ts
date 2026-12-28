import type { LiveState } from '@pahcer/protocol/live';

/** 終わった実行を通知で伝える一文。 */
export function liveFinishedText(live: LiveState): string {
  if (live.executionId === '') {
    return '実行できませんでした。ページで理由を確認してください。';
  }
  const failed = live.failed > 0 ? `、失敗 ${live.failed} 件` : '';
  const versus = live.versusPrevious;
  let compared = '';
  if (versus !== null) {
    const change = versus.averageRelativeScore - versus.baseAverageRelativeScore;
    compared = `（前回より ${change >= 0 ? '+' : '−'}${Math.abs(change).toFixed(2)}）`;
  }
  return `実行が終わりました。相対スコア ${live.averageRelativeScore.toFixed(2)}${compared}${failed}`;
}
