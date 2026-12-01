/**
 * 验证码智能提取解析器 (Verification Code Parser)
 * 能够从邮件标题、纯文本预览和 HTML 内容中精准提取 4-8 位数字或字母验证码
 * 针对 Cloudflare Workers 免费版 10ms CPU 时间片做防回溯与截断优化
 */

const KEYWORDS = [
  '验证码', '动态码', '校验码', '安全码', '确认码',
  'verification code', 'verify code', 'security code', 'confirmation code',
  'one-time passcode', 'one-time password', 'passcode', 'otp', 'pin',
  'auth code', 'access code'
];

const STOP_WORDS = new Set([
  'here', 'your', 'this', 'from', 'with', 'have', 'when', 'what', 'then',
  'some', 'into', 'only', 'also', 'more', 'mail', 'team', 'code', 'help',
  'user', 'pass', 'view', 'click', 'open', 'send', 'sent', 'read', 'free'
]);

const MAX_HTML_SCAN_CHARS = 24 * 1024;

// 模块级预编译正则，避免重复编译开销
const EXPLICIT_REGEXES = [
  /(?:验证码|动态码|校验码|安全码|确认码|otp|passcode|pin)(?:\s+is|\s*为|\s*是)?[:：\t ]*([A-Za-z0-9]{4,8})\b/i,
  /(?:verification|confirmation|security|auth|access)\s+code(?:\s+is)?[:：\t ]*([A-Za-z0-9]{4,8})\b/i,
  /(?:enter|use|with)\s+(?:code|pin)[:：\t ]*([A-Za-z0-9]{4,8})\b/i,
  /【[^】]{1,40}】[^0-9\r\n]{0,40}([0-9]{4,8})/i, // 中文通知短信/邮件格式【某某平台】您的验证码是 123456
  /([0-9]{4,8})\s*(?:为您的|是您的|是本次)/i,
  /(?:code|pin)[:：\t ]+([0-9]{4,8})\b/i,
];

const HTML_STYLED_PATTERN = /<(?:span|strong|b|div|p|td|h[1-6])[^>]{0,240}style="[^"]{0,240}(?:font-size:\s*(?:[2-4]\d|1[89])px|letter-spacing)[^"]{0,240}"[^>]{0,120}>\s*([A-Za-z0-9]{4,8})\s*<\//i;
const HTML_SIMPLE_TAG_PATTERN = /<(?:span|strong|b|h[1-4])[^>]{0,160}>\s*([0-9]{4,8})\s*<\//i;
const FOUR_DIGIT_RE = /^[0-9]{4}$/;
const LOWERCASE_WORD_RE = /^[a-z]+$/;
const NUMBER_TOKEN_RE = /\b([0-9]{4,8})\b/g;

export function extractVerificationCode(subject?: string, bodyPreview?: string, bodyHtml?: string): string | undefined {
  const s = subject || '';
  const preview = bodyPreview || '';
  const textToScan = `${s}\n${preview}`;

  // 1. 显式的单行关键词后跟随验证码（最快路径，极低 CPU）
  for (const regex of EXPLICIT_REGEXES) {
    const match = textToScan.match(regex);
    if (match && match[1]) {
      const code = match[1].trim();
      if (isValidCandidate(code)) {
        return code;
      }
    }
  }

  // 2. 如果标题或纯文本摘要已明确包含关键词，先直接从摘要提取纯数字（避免扫描大 HTML）
  const lowerText = textToScan.toLowerCase();
  const hasKeyword = KEYWORDS.some(k => lowerText.includes(k));
  if (hasKeyword) {
    const numberMatches = textToScan.match(NUMBER_TOKEN_RE);
    if (numberMatches) {
      for (const num of numberMatches) {
        if (isValidCandidate(num)) {
          return num;
        }
      }
    }
  }

  // 3. 仅当前两步未命中时，扫描截断后的 HTML（上限 24KB，防止广告邮件正则回溯耗尽 10ms CPU）
  if (bodyHtml && bodyHtml.length > 0) {
    const htmlCode = extractFromHtml(bodyHtml);
    if (htmlCode && isValidCandidate(htmlCode)) {
      return htmlCode;
    }
  }

  return undefined;
}

function extractFromHtml(html: string): string | undefined {
  const snippet = html.length > MAX_HTML_SCAN_CHARS ? html.slice(0, MAX_HTML_SCAN_CHARS) : html;

  const styledMatch = snippet.match(HTML_STYLED_PATTERN);
  if (styledMatch && styledMatch[1]) {
    const val = styledMatch[1].trim();
    if (isValidCandidate(val)) {
      return val;
    }
  }

  const simpleMatch = snippet.match(HTML_SIMPLE_TAG_PATTERN);
  if (simpleMatch && simpleMatch[1]) {
    const val = simpleMatch[1].trim();
    if (isValidCandidate(val)) {
      return val;
    }
  }

  return undefined;
}

function isValidCandidate(val: string): boolean {
  if (!val || val.length < 4 || val.length > 8) return false;

  // 过滤常用英语停用词
  if (STOP_WORDS.has(val.toLowerCase())) return false;

  // 纯数字检查：避免误判年份 (比如 1990 - 2035)
  if (FOUR_DIGIT_RE.test(val)) {
    const n = parseInt(val, 10);
    if (n >= 1990 && n <= 2035) {
      return false;
    }
  }

  // 如果包含字母，但没有数字且全小写，通常是普通单词而非验证码
  if (LOWERCASE_WORD_RE.test(val)) {
    return false;
  }

  return true;
}
