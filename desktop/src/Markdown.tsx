import React, { useState } from 'react';
import { CheckIcon, CopyIcon } from './icons';

interface MarkdownProps {
  content: string;
  copyLabel: string;
  copiedLabel: string;
  onCopy: (text: string) => void;
}

interface Block {
  type: 'table' | 'code' | 'heading' | 'list' | 'quote' | 'paragraph';
  rows?: string[][];
  lang?: string;
  level?: number;
  ordered?: boolean;
  text?: string;
  items?: string[];
}

function cells(line: string) {
  return line
    .trim()
    .replace(/^\||\|$/g, '')
    .split(/(?<!\\)\|/)
    .map((cell) => cell.trim().replace(/\\\|/g, '|'));
}

function tableHeader(lines: string[], i: number) {
  if (!lines[i]?.includes('|') || !lines[i + 1]?.includes('|')) return false;
  const rule = cells(lines[i + 1]);
  return rule.length === cells(lines[i]).length && rule.every((cell) => /^:?-{3,}:?$/.test(cell));
}

function parseBlocks(src: string): Block[] {
  const lines = src.replace(/\r\n/g, '\n').split('\n');
  const blocks: Block[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Fenced code block
    const fence = line.match(/^(`{3,})(.*)$/);
    if (fence) {
      const lang = fence[2].trim().split(/\s+/)[0];
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].startsWith(fence[1])) {
        codeLines.push(lines[i]);
        i++;
      }
      if (i < lines.length) i++; // skip closing fence
      blocks.push({ type: 'code', lang, text: codeLines.join('\n') });
      continue;
    }

    if (!line.trim()) {
      i++;
      continue;
    }

    if (tableHeader(lines, i)) {
      const rows = [cells(line)];
      i += 2;
      while (i < lines.length && lines[i].includes('|') && !lines[i].startsWith('```')) {
        rows.push(cells(lines[i++]));
      }
      blocks.push({ type: 'table', rows });
      continue;
    }

    // Heading
    const heading = line.match(/^(#{1,3})\s+(.+)$/);
    if (heading) {
      blocks.push({ type: 'heading', level: heading[1].length, text: heading[2].trim() });
      i++;
      continue;
    }

    // Blockquote
    if (line.startsWith('>')) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].startsWith('>')) {
        quoteLines.push(lines[i].replace(/^>\s?/, ''));
        i++;
      }
      blocks.push({ type: 'quote', text: quoteLines.join('\n') });
      continue;
    }

    // Unordered or ordered list
    const ulMatch = line.match(/^\s*[-*]\s+(.+)$/);
    const olMatch = line.match(/^\s*\d+\.\s+(.+)$/);
    if (ulMatch || olMatch) {
      const ordered = !!olMatch;
      const items: string[] = [];
      while (i < lines.length) {
        const m = ordered ? lines[i].match(/^\s*\d+\.\s+(.+)$/) : lines[i].match(/^\s*[-*]\s+(.+)$/);
        if (!m) break;
        items.push(m[1]);
        i++;
      }
      blocks.push({ type: 'list', ordered, items });
      continue;
    }

    // Paragraph (collect contiguous plain lines)
    const para: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() &&
      !tableHeader(lines, i) &&
      !lines[i].startsWith('```') &&
      !lines[i].startsWith('>') &&
      !/^#{1,3}\s+/.test(lines[i]) &&
      !/^\s*([-*]|\d+\.)\s+/.test(lines[i])
    ) {
      para.push(lines[i]);
      i++;
    }
    if (!para.length) para.push(lines[i++]);
    blocks.push({ type: 'paragraph', text: para.join('\n') });
  }
  return blocks;
}

// Safely renders inline `code` and **bold** spans without dangerouslySetInnerHTML.
function renderInline(text: string): React.ReactNode[] {
  const nodes: React.ReactNode[] = [];
  const pattern = /(`[^`]+`|\*\*[^*]+\*\*)/g;
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  let key = 0;
  while ((match = pattern.exec(text)) !== null) {
    if (match.index > lastIndex) {
      nodes.push(text.slice(lastIndex, match.index));
    }
    const token = match[0];
    if (token.startsWith('`') && token.endsWith('`')) {
      nodes.push(
        <code key={key++} className="md-inline-code">
          {token.slice(1, -1)}
        </code>
      );
    } else if (token.startsWith('**') && token.endsWith('**')) {
      nodes.push(<strong key={key++}>{token.slice(2, -2)}</strong>);
    }
    lastIndex = match.index + token.length;
  }
  if (lastIndex < text.length) {
    nodes.push(text.slice(lastIndex));
  }
  return nodes;
}

function CodeBlock({
  lang,
  code,
  copyLabel,
  copiedLabel,
  onCopy,
}: {
  lang: string;
  code: string;
  copyLabel: string;
  copiedLabel: string;
  onCopy: (text: string) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const [copied, setCopied] = useState(false);
  return (
    <div className="md-code-wrap">
      <div className="md-code-head">
        <span className="mono">{lang || 'text'}</span>
        <button
          type="button"
          className="btn-ghost"
          style={{ minHeight: 24, padding: '2px 8px', fontSize: 12 }}
          onClick={() => {
            onCopy(code);
            setCopied(true);
            window.setTimeout(() => setCopied(false), 1600);
          }}
        >
          {copied ? <CheckIcon /> : <CopyIcon />}
          {copied ? copiedLabel : copyLabel}
        </button>
      </div>
      <pre className="md-pre">
        <code>{expanded ? code : code.slice(0, 12000)}</code>
      </pre>
      {code.length > 12000 && (
        <button
          className="btn btn-sm"
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded((value) => !value)}
        >
          {expanded ? '−' : '+'} {code.length.toLocaleString()}{' '}
          {copyLabel === '复制' ? '字符' : 'characters'}
        </button>
      )}
    </div>
  );
}

export function Markdown({ content, copyLabel, copiedLabel, onCopy }: MarkdownProps) {
  const blocks = React.useMemo(() => parseBlocks(content), [content]);
  return (
    <div className="md-root">
      {blocks.map((block, idx) => {
        switch (block.type) {
          case 'table': {
            const [header, ...rows] = block.rows!;
            return (
              <div key={idx} className="md-table" tabIndex={0}>
                <table>
                  <thead>
                    <tr>
                      {header.map((cell, j) => (
                        <th key={j} scope="col">
                          {renderInline(cell)}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row, k) => (
                      <tr key={k}>
                        {row.map((cell, j) => (
                          <td key={j}>{renderInline(cell)}</td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            );
          }
          case 'code':
            return (
              <CodeBlock
                key={idx}
                lang={block.lang || ''}
                code={block.text || ''}
                copyLabel={copyLabel}
                copiedLabel={copiedLabel}
                onCopy={onCopy}
              />
            );
          case 'heading':
            if (block.level === 1)
              return (
                <h2 key={idx} className="md-h1">
                  {renderInline(block.text || '')}
                </h2>
              );
            if (block.level === 2)
              return (
                <h3 key={idx} className="md-h2">
                  {renderInline(block.text || '')}
                </h3>
              );
            return (
              <h4 key={idx} className="md-h3">
                {renderInline(block.text || '')}
              </h4>
            );
          case 'quote':
            return (
              <blockquote key={idx} className="md-quote">
                {renderInline(block.text || '')}
              </blockquote>
            );
          case 'list':
            if (block.ordered) {
              return (
                <ol key={idx} className="md-list">
                  {(block.items || []).map((item, j) => (
                    <li key={j}>{renderInline(item)}</li>
                  ))}
                </ol>
              );
            }
            return (
              <ul key={idx} className="md-list">
                {(block.items || []).map((item, j) => (
                  <li key={j}>{renderInline(item)}</li>
                ))}
              </ul>
            );
          default:
            return (
              <p key={idx} className="md-p">
                {renderInline(block.text || '')}
              </p>
            );
        }
      })}
    </div>
  );
}
