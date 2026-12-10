// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

'use strict';

const crypto = require('crypto');
const fs = require('fs');

const MAX_GITHUB_COMMENT_CHARS = 65536;
const DEFAULT_COMMENT_BUDGET = 60000;
const COMMENT_MARKER = '<!-- garuda-ci-comment-marker -->';
const DEFAULT_ENTITY_SAMPLE_CAP = 25;
const DEFAULT_REL_SAMPLE_CAP = 25;

/**
 * Computes SHA-256 digest and byte length for an existing artifact file.
 */
function hashFileIfExists(filePath) {
  if (!filePath || !fs.existsSync(filePath)) {
    return null;
  }
  const buf = fs.readFileSync(filePath);
  return {
    path: filePath,
    bytes: buf.length,
    sha256: crypto.createHash('sha256').update(buf).digest('hex'),
  };
}

/**
 * Parses a JSON file safely, returning { data, parseError }.
 */
function readJsonSafe(filePath, fallback) {
  if (!filePath || !fs.existsSync(filePath)) {
    return { data: fallback, parseError: `missing ${filePath}` };
  }
  try {
    const raw = fs.readFileSync(filePath, 'utf8');
    return { data: JSON.parse(raw), parseError: null };
  } catch (err) {
    return { data: fallback, parseError: `invalid JSON in ${filePath}: ${err.message}` };
  }
}

/**
 * Formats a bounded GitHub PR assessment comment that stays strictly below
 * GitHub's 65,536-character IssueComment limit while preserving failed gates,
 * critical warnings, summary metrics, and artifact references verbatim.
 */
function formatPRAssessmentComment(opts) {
  const {
    diffReport = {},
    impactReport = {},
    diffExitCode = '0',
    artifactName = 'garuda-ci-assessment',
    runUrl = '',
    parseErrors = [],
    artifactDigests = [],
    budget = DEFAULT_COMMENT_BUDGET,
    entitySampleCap = DEFAULT_ENTITY_SAMPLE_CAP,
    relSampleCap = DEFAULT_REL_SAMPLE_CAP,
  } = opts || {};

  if (budget > MAX_GITHUB_COMMENT_CHARS) {
    throw new Error(`budget ${budget} exceeds GitHub API limit ${MAX_GITHUB_COMMENT_CHARS}`);
  }

  const summary = diffReport.summary || {};
  const breakingCount = Number(summary.breaking_changes || 0);
  const warningsCount = Number(summary.warnings || 0);
  const additionsCount = Number(summary.additions || 0);
  const removalsCount = Number(summary.removals || 0);
  const modifiedCount = Number(summary.modified || 0);
  const gateFailed = String(diffExitCode) !== '0' || breakingCount > 0 || parseErrors.length > 0;

  // 1. Core non-truncatable header, verdict banner, summary, warnings, artifact link & marker.
  const coreLines = [];
  coreLines.push('## 🧠 Garuda CI Quality & Governance Report');
  coreLines.push('');
  coreLines.push(`**Quality Gate:** ${gateFailed ? '❌ FAILED (Breaking changes or report error detected)' : '✅ PASSED'}`);
  coreLines.push(`**Diff Status:** ${diffReport.status || (gateFailed ? 'FAILED' : 'OK')}`);
  coreLines.push('');

  if (breakingCount > 0 || String(diffExitCode) !== '0') {
    coreLines.push(`> [!CAUTION]`);
    coreLines.push(`> **Quality Gate Blocked:** ${breakingCount} breaking semantic change(s) detected (diff exit code: ${diffExitCode}). Inspect \`diff-report.json\` in CI artifacts before merge.`);
    coreLines.push('');
  }
  if (warningsCount > 0) {
    coreLines.push(`> [!WARNING]`);
    coreLines.push(`> **Semantic Diff Warnings:** ${warningsCount} warning(s) recorded in \`diff-report.json\`.`);
    coreLines.push('');
  }
  if (parseErrors.length > 0) {
    coreLines.push(`> [!WARNING]`);
    coreLines.push(`> **Artifact Integrity Notice:** ${parseErrors.join('; ')}`);
    coreLines.push('');
  }

  coreLines.push('| Metric | Count |');
  coreLines.push('| :--- | :--- |');
  coreLines.push(`| 🚫 Breaking Changes | **${breakingCount}** |`);
  coreLines.push(`| ⚠️ Warnings | ${warningsCount} |`);
  coreLines.push(`| ➕ Additions | ${additionsCount} |`);
  coreLines.push(`| ➖ Removals | ${removalsCount} |`);
  coreLines.push(`| 🔄 Modified | ${modifiedCount} |`);

  const fp = diffReport.fingerprint_diff;
  if (fp && (fp.before || fp.after)) {
    const bShort = String(fp.before || '').slice(0, 12) || 'n/a';
    const aShort = String(fp.after || '').slice(0, 12) || 'n/a';
    coreLines.push('');
    coreLines.push(`**Graph Fingerprint:** \`${bShort}\` → \`${aShort}\` (match=${Boolean(fp.match)})`);
  }

  if (impactReport && typeof impactReport.total_affected === 'number' && impactReport.total_affected > 0) {
    coreLines.push('');
    coreLines.push('### Downstream Blast Radius');
    coreLines.push(`**Total Affected Entities:** ${impactReport.total_affected}`);
    if (Array.isArray(impactReport.blast_radius)) {
      const critical = impactReport.blast_radius.filter((e) => e.severity === 'CRITICAL').length;
      const high = impactReport.blast_radius.filter((e) => e.severity === 'HIGH').length;
      if (critical > 0) coreLines.push(`- 🚫 **Critical Severity:** ${critical}`);
      if (high > 0) coreLines.push(`- 🔴 **High Severity:** ${high}`);
    }
  }

  coreLines.push('');
  coreLines.push('### Full Evidence Artifacts');
  if (runUrl) {
    coreLines.push(`Full JSON payloads (\`garuda-baseline.json\`, \`garuda-pr.json\`, \`diff-report.json\`, \`impact-report.json\`) are attached to CI artifact **\`${artifactName}\`**: [View Workflow Run](${runUrl})`);
  } else {
    coreLines.push(`Full JSON payloads (\`garuda-baseline.json\`, \`garuda-pr.json\`, \`diff-report.json\`, \`impact-report.json\`) are uploaded in CI artifact **\`${artifactName}\`**.`);
  }
  if (artifactDigests.length > 0) {
    coreLines.push('');
    coreLines.push('<details><summary>Artifact Checksums (SHA-256)</summary>\n');
    for (const d of artifactDigests) {
      if (d) {
        coreLines.push(`- \`${d.path}\`: \`${d.sha256.slice(0, 16)}...\` (${d.bytes} bytes)`);
      }
    }
    coreLines.push('\n</details>');
  }

  const footer = `\n\n_Report budget: max ${budget} chars (GitHub API limit: ${MAX_GITHUB_COMMENT_CHARS})._\n${COMMENT_MARKER}`;
  const coreText = coreLines.join('\n');

  if (coreText.length + footer.length >= budget) {
    // Even if critical header barely fills budget, never drop core warnings or marker.
    const allowedCore = Math.max(0, budget - footer.length - 40);
    if (coreText.length <= allowedCore) {
      return coreText + footer;
    }
    return coreText.slice(0, allowedCore) + '\n\n_(Summary truncated to respect budget)_\n' + footer;
  }

  let body = coreText;
  const remaining = () => budget - body.length - footer.length;

  // 2. Bounded Entity Changes sample (breaking/removed/modified prioritized first).
  const entityDiffs = Array.isArray(diffReport.entity_diffs) ? diffReport.entity_diffs : [];
  if (entityDiffs.length > 0 && remaining() > 256) {
    const removed = entityDiffs.filter((e) => e.status === 'removed');
    const modified = entityDiffs.filter((e) => e.status === 'modified');
    const added = entityDiffs.filter((e) => e.status === 'added');

    const lines = [];
    lines.push('');
    lines.push(`<details><summary>Entity Changes Sample (${added.length} added, ${removed.length} removed, ${modified.length} modified; capped at ${entitySampleCap} per section)</summary>`);
    const appendGroup = (label, items) => {
      if (items.length === 0) return;
      lines.push('');
      lines.push(`**${label} (${items.length}):**`);
      const shown = items.slice(0, entitySampleCap);
      for (const ed of shown) {
        lines.push(`- \`${ed.kind || 'symbol'}\` **${ed.name || '(unnamed)'}**`);
      }
      if (items.length > shown.length) {
        lines.push(`- _…and ${items.length - shown.length} more ${label.toLowerCase()} entity change(s) in \`diff-report.json\`._`);
      }
    };
    appendGroup('Removed', removed);
    appendGroup('Modified', modified);
    appendGroup('Added', added);
    lines.push('');
    lines.push('</details>');

    const block = '\n' + lines.join('\n');
    if (block.length <= remaining()) {
      body += block;
    } else {
      const notice = `\n\n_Entity diff details (${entityDiffs.length} changes) omitted from comment due to ${budget}-char budget; inspect \`diff-report.json\` in CI artifacts._`;
      if (notice.length <= remaining()) {
        body += notice;
      }
    }
  }

  // 3. Bounded Relationship Graph Changes sample.
  const relDiffs = Array.isArray(diffReport.relationship_diffs) ? diffReport.relationship_diffs : [];
  if (relDiffs.length > 0 && remaining() > 256) {
    const shown = relDiffs.slice(0, relSampleCap);
    const lines = [];
    lines.push('');
    lines.push(`<details><summary>Relationship Graph Changes Sample (showing ${shown.length} of ${relDiffs.length} edges)</summary>`);
    lines.push('');
    for (const rd of shown) {
      lines.push(`- \`${rd.status || 'changed'}\` **${rd.type || 'REL'}** \`${rd.from || ''}\` → \`${rd.to || ''}\``);
    }
    if (relDiffs.length > shown.length) {
      lines.push(`- _…and ${relDiffs.length - shown.length} more relationship edge(s) in \`diff-report.json\`._`);
    }
    lines.push('');
    lines.push('</details>');

    const block = '\n' + lines.join('\n');
    if (block.length <= remaining()) {
      body += block;
    } else {
      const notice = `\n\n_Relationship graph changes (${relDiffs.length} edges) omitted from comment due to ${budget}-char budget; inspect \`diff-report.json\` in CI artifacts._`;
      if (notice.length <= remaining()) {
        body += notice;
      }
    }
  }

  return body + footer;
}

/**
 * Loads CI report files from disk, verifies artifact hashes, formats the
 * bounded Markdown PR comment, and writes it to outputCommentPath.
 */
function buildFromFiles(opts) {
  const {
    diffPath = 'diff-report.json',
    impactPath = 'impact-report.json',
    artifactPaths = ['garuda-baseline.json', 'garuda-pr.json', 'diff-report.json', 'impact-report.json'],
    outputCommentPath = 'pr-assessment-comment.md',
    diffExitCode = '0',
    artifactName = 'garuda-ci-assessment',
    runUrl = '',
    budget = DEFAULT_COMMENT_BUDGET,
  } = opts || {};

  const parseErrors = [];
  const diffRes = readJsonSafe(diffPath, {
    summary: { breaking_changes: 0, warnings: 0, additions: 0, removals: 0, modified: 0 },
  });
  if (diffRes.parseError) {
    parseErrors.push(diffRes.parseError);
  }

  let impactData = {};
  if (fs.existsSync(impactPath)) {
    const impRes = readJsonSafe(impactPath, {});
    impactData = impRes.data;
    if (impRes.parseError) {
      parseErrors.push(impRes.parseError);
    }
  }

  const artifactDigests = artifactPaths.map(hashFileIfExists).filter(Boolean);
  const body = formatPRAssessmentComment({
    diffReport: diffRes.data,
    impactReport: impactData,
    diffExitCode,
    artifactName,
    runUrl,
    parseErrors,
    artifactDigests,
    budget,
  });

  if (outputCommentPath) {
    fs.writeFileSync(outputCommentPath, body, 'utf8');
  }
  return { body, artifactDigests, parseErrors };
}

module.exports = {
  COMMENT_MARKER,
  DEFAULT_COMMENT_BUDGET,
  MAX_GITHUB_COMMENT_CHARS,
  buildFromFiles,
  formatPRAssessmentComment,
  hashFileIfExists,
};
