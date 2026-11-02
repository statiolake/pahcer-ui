import { type FormEvent, useId, useState } from 'react';

import type { RunOptions } from '../../types';
import { Button } from '../common/Button';

const MIN_SEED = 0;
const USE_CONFIG_PLACEHOLDER = '(設定値を使う)';

type RunOptionsPanelProps = {
  onRun: (options: RunOptions) => void;
};

type SeedInputParseResult =
  | { kind: 'empty' }
  | { kind: 'invalid' }
  | { kind: 'number'; value: number };

type NormalizedSeedRange = {
  startSeed: number | undefined;
  endSeed: number | undefined;
};

export function RunOptionsPanel(props: RunOptionsPanelProps) {
  const startSeedId = useId();
  const endSeedId = useId();
  const freezeBestScoresId = useId();
  const enableGitIntegrationId = useId();

  const [startSeedInput, setStartSeedInput] = useState('');
  const [endSeedInput, setEndSeedInput] = useState('');
  const [freezeBestScores, setFreezeBestScores] = useState(false);
  const [enableGitIntegration, setEnableGitIntegration] = useState<boolean | undefined>(undefined);

  const startSeedParseResult = parseSeedInput(startSeedInput);
  const endSeedParseResult = parseSeedInput(endSeedInput);
  const endSeedMin =
    startSeedParseResult.kind === 'number' && startSeedParseResult.value >= MIN_SEED
      ? startSeedParseResult.value + 1
      : MIN_SEED;
  const startSeedInvalid = isInvalidStartSeed(startSeedParseResult);
  const endSeedInvalid = isInvalidEndSeed(startSeedParseResult, endSeedParseResult);
  const canSubmit = !startSeedInvalid && !endSeedInvalid;

  function handleStartSeedBlur() {
    setStartSeedInput(formatSeedInput(startSeedParseResult));
  }

  function handleEndSeedBlur() {
    setEndSeedInput(formatSeedInput(endSeedParseResult));
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    if (!canSubmit) {
      return;
    }

    const normalizedRange = normalizeSeedRange(startSeedInput, endSeedInput);
    setStartSeedInput(formatSeedValue(normalizedRange.startSeed));
    setEndSeedInput(formatSeedValue(normalizedRange.endSeed));

    props.onRun({
      startSeed: normalizedRange.startSeed,
      endSeed: normalizedRange.endSeed,
      freezeBestScores,
      enableGitIntegration,
    });
  }

  const caseCount =
    startSeedParseResult.kind === 'number' && endSeedParseResult.kind === 'number' && canSubmit
      ? endSeedParseResult.value - startSeedParseResult.value
      : undefined;

  return (
    <form className="runOptionsPanel" noValidate onSubmit={handleSubmit}>
      <div className="runOptionsSeeds">
        <div className="formField">
          <label htmlFor={startSeedId}>開始 Seed</label>
          <input
            id={startSeedId}
            type="number"
            min={MIN_SEED}
            placeholder={USE_CONFIG_PLACEHOLDER}
            step={1}
            value={startSeedInput}
            aria-invalid={startSeedInvalid}
            onBlur={handleStartSeedBlur}
            onChange={(event) => setStartSeedInput(event.target.value)}
          />
        </div>
        <div className="formField">
          <label htmlFor={endSeedId}>終了 Seed (含まない)</label>
          <input
            id={endSeedId}
            type="number"
            min={endSeedMin}
            placeholder={USE_CONFIG_PLACEHOLDER}
            step={1}
            value={endSeedInput}
            aria-invalid={endSeedInvalid}
            onBlur={handleEndSeedBlur}
            onChange={(event) => setEndSeedInput(event.target.value)}
          />
        </div>
      </div>
      <div className="fieldHelp">
        {caseCount === undefined
          ? '空欄の項目は pahcer_config.toml の値を使います。範囲は [開始, 終了) です。'
          : `${caseCount} ケース (seed ${startSeedParseResult.kind === 'number' ? startSeedParseResult.value : ''} 〜 ${endSeedParseResult.kind === 'number' ? endSeedParseResult.value - 1 : ''})`}
      </div>
      <div className="checkboxControl">
        <input
          id={freezeBestScoresId}
          type="checkbox"
          checked={freezeBestScores}
          onChange={(event) => setFreezeBestScores(event.target.checked)}
        />
        <label htmlFor={freezeBestScoresId} title="--freeze-best-scores">
          ベストスコアを更新しない
        </label>
      </div>
      <div className="checkboxControl">
        <input
          id={enableGitIntegrationId}
          type="checkbox"
          checked={enableGitIntegration === true}
          onChange={(event) => setEnableGitIntegration(event.target.checked)}
        />
        <label
          htmlFor={enableGitIntegrationId}
          title="実行前後で結果と差分をコミットして比較できるようにします"
        >
          Git 連携を使う
        </label>
      </div>
      <div className="formActions">
        <Button variant="primary" type="submit" disabled={!canSubmit}>
          実行
        </Button>
      </div>
    </form>
  );
}

function parseSeedInput(value: string): SeedInputParseResult {
  const trimmedValue = value.trim();
  if (!trimmedValue) {
    return { kind: 'empty' };
  }

  const parsedValue = Number(trimmedValue);
  if (!Number.isFinite(parsedValue)) {
    return { kind: 'invalid' };
  }

  return { kind: 'number', value: parsedValue };
}

function normalizeSeedRange(startSeedInput: string, endSeedInput: string): NormalizedSeedRange {
  return {
    startSeed: parsedSeedValue(parseSeedInput(startSeedInput)),
    endSeed: parsedSeedValue(parseSeedInput(endSeedInput)),
  };
}

function isInvalidStartSeed(parseResult: SeedInputParseResult): boolean {
  return parseResult.kind === 'invalid' || isNegativeSeed(parseResult);
}

function isInvalidEndSeed(
  startSeedParseResult: SeedInputParseResult,
  endSeedParseResult: SeedInputParseResult,
): boolean {
  if (endSeedParseResult.kind === 'invalid' || isNegativeSeed(endSeedParseResult)) {
    return true;
  }

  if (startSeedParseResult.kind !== 'number' || endSeedParseResult.kind !== 'number') {
    return false;
  }

  return endSeedParseResult.value <= startSeedParseResult.value;
}

function isNegativeSeed(parseResult: SeedInputParseResult): boolean {
  return parseResult.kind === 'number' && parseResult.value < MIN_SEED;
}

function parsedSeedValue(parseResult: SeedInputParseResult): number | undefined {
  return parseResult.kind === 'number' ? parseResult.value : undefined;
}

function formatSeedInput(parseResult: SeedInputParseResult): string {
  return formatSeedValue(parsedSeedValue(parseResult));
}

function formatSeedValue(value: number | undefined): string {
  return value === undefined ? '' : String(value);
}
