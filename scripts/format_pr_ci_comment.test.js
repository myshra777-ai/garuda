// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');

const {
  COMMENT_MARKER,
  DEFAULT_COMMENT_BUDGET,
  MAX_GITHUB_COMMENT_CHARS,
  buildFromFiles,
  formatPRAssessmentComment,
} = require('./format_pr_ci_comment.js');

test('bounds oversized diff reports (>250KB) strictly below GitHub 65536-char limit while keeping gate warnings and artifacts', () => {
  const entityDiffs = [];
  for (let i = 0; i < 2000; i += 1) {
    entityDiffs.push({
      entity_id: `ent-${i}`,
      kind: 'function',
      name: `github.com/myshra777-ai/garuda/internal/very/long/package/path/FunctionNumber_${i}`,
      file: `internal/pkg/file_${i}.go`,
      status: i % 3 === 0 ? 'removed' : i % 3 === 1 ? 'modified' : 'added',
      impact: i % 5,
    });
  }
  const relDiffs = [];
  for (let i = 0; i < 2500; i += 1) {
    relDiffs.push({
      from: `github.com/myshra777-ai/garuda/pkg/Caller_${i}`,
      to: `github.com/myshra777-ai/garuda/pkg/Callee_${i}`,
      type: 'CALLS',
      status: 'added',
    });
  }
  const oversizedReport = {
    status: 'BREAKING',
    fingerprint_diff: {
      before: '5806cda4e7677f5afbe005e14d9ad0e2b1ce0f69',
      after: '417abb7771862f0619f5d9dc33427472cb527f03',
      match: false,
    },
    summary: {
      breaking_changes: 14,
      warnings: 7,
      additions: 666,
      removals: 667,
      modified: 667,
    },
    entity_diffs: entityDiffs,
    relationship_diffs: relDiffs,
  };

  assert.ok(JSON.stringify(oversizedReport, null, 2).length > 250000);

  const body = formatPRAssessmentComment({
    diffReport: oversizedReport,
    impactReport: {
      total_affected: 276,
      blast_radius: [
        { severity: 'CRITICAL' },
        { severity: 'CRITICAL' },
        { severity: 'HIGH' },
      ],
    },
    diffExitCode: '1',
    artifactName: 'garuda-ci-assessment-48625871158',
    runUrl: 'https://github.com/myshra777-ai/garuda/actions/runs/48625871158',
  });

  assert.ok(body.length <= DEFAULT_COMMENT_BUDGET, `expected <= ${DEFAULT_COMMENT_BUDGET}, got ${body.length}`);
  assert.ok(body.length < MAX_GITHUB_COMMENT_CHARS, `expected < ${MAX_GITHUB_COMMENT_CHARS}, got ${body.length}`);
  assert.ok(body.includes(COMMENT_MARKER), 'must preserve HTML comment marker');
  assert.ok(body.includes('FAILED'), 'must preserve failed quality gate status');
  assert.ok(body.includes('14 breaking semantic change(s) detected'), 'must preserve breaking-change count');
  assert.ok(body.includes('7 warning(s) recorded'), 'must preserve warning banner');
  assert.ok(body.includes('garuda-ci-assessment-48625871158'), 'must reference uploaded CI artifact');
  assert.ok(body.includes('diff-report.json'), 'must reference full JSON artifact file');
  assert.ok(body.includes('and 642 more removed entity change(s)'), 'must report omitted entity sample remainder');
});

test('surfaces malformed diff-report.json as failed gate warning instead of silent pass', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'garuda-ci-comment-'));
  try {
    const diffPath = path.join(dir, 'diff-report.json');
    const impactPath = path.join(dir, 'impact-report.json');
    const outPath = path.join(dir, 'pr-assessment-comment.md');
    fs.writeFileSync(diffPath, '{broken json', 'utf8');
    fs.writeFileSync(impactPath, JSON.stringify({ total_affected: 3 }), 'utf8');

    const { body, parseErrors, artifactDigests } = buildFromFiles({
      diffPath,
      impactPath,
      artifactPaths: [diffPath, impactPath],
      outputCommentPath: outPath,
      diffExitCode: '0',
      artifactName: 'garuda-ci-assessment-test',
    });

    assert.equal(parseErrors.length, 1);
    assert.equal(artifactDigests.length, 2);
    assert.match(artifactDigests[0].sha256, /^[0-9a-f]{64}$/);
    assert.ok(fs.existsSync(outPath));
    assert.ok(body.includes('❌ FAILED'), 'corrupt diff artifact must fail quality gate banner');
    assert.ok(body.includes('Artifact Integrity Notice'), 'must surface parse error');
    assert.ok(body.includes(COMMENT_MARKER));
    assert.ok(body.length <= DEFAULT_COMMENT_BUDGET);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('buildFromFiles preserves artifact SHA-256 digests and stays bounded under tight budget', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'garuda-ci-tight-'));
  try {
    const diffPath = path.join(dir, 'diff-report.json');
    const impactPath = path.join(dir, 'impact-report.json');
    const outPath = path.join(dir, 'pr-assessment-comment.md');

    const bigEntities = Array.from({ length: 400 }, (_, i) => ({
      kind: 'method',
      name: `LongEntityName_${i}_` + 'X'.repeat(80),
      status: 'added',
    }));
    fs.writeFileSync(diffPath, JSON.stringify({
      summary: { breaking_changes: 0, warnings: 2, additions: 400, removals: 0, modified: 0 },
      entity_diffs: bigEntities,
      relationship_diffs: [],
    }), 'utf8');
    fs.writeFileSync(impactPath, JSON.stringify({ total_affected: 12 }), 'utf8');

    const { body } = buildFromFiles({
      diffPath,
      impactPath,
      artifactPaths: [diffPath, impactPath],
      outputCommentPath: outPath,
      diffExitCode: '0',
      artifactName: 'garuda-ci-assessment-tight',
      budget: 4000,
    });

    assert.ok(body.length <= 4000, `expected <= 4000, got ${body.length}`);
    assert.ok(body.includes('2 warning(s) recorded'), 'warning banner must remain intact');
    assert.ok(body.includes('garuda-ci-assessment-tight'), 'artifact name must remain intact');
    assert.ok(body.includes(COMMENT_MARKER), 'marker must remain intact');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
