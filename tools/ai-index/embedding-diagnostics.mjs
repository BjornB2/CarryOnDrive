// Diagnostics are categories only: never return provider text, paths or prompts.
const LIMIT = 8192;
const categories = [
  ['memory-insufficient', /out of memory|not enough (?:system )?memory|insufficient (?:system )?memory|requires more (?:system )?memory|cannot allocate memory|failed to allocate|memory allocation failed|\boom\b/i],
  ['cpu-instruction-unsupported', /illegal instruction|unsupported cpu|cpu does not support|\bsigill\b/i],
  ['cxx-runtime-missing', /glibcxx_[\d.]+.*not found|libstdc\+\+.*(?:not found|cannot open)|msvcp\d*\.dll.*(?:missing|not found)/i],
  ['c-runtime-missing', /glibc_[\d.]+.*not found|vcruntime\d*\.dll.*(?:missing|not found)/i],
  ['runner-library-missing', /error while loading shared libraries|cannot open shared object file|library not loaded|failed to load (?:dynamic |shared )?library|unable to load (?:dynamic |shared )?library|dll.*(?:not found|missing)|(?:not found|missing).*\.dll/i],
  ['backend-gpu-failed', /cuda (?:error|failed)|vulkan (?:error|failed)|failed to initialize (?:cuda|vulkan|gpu)|failed to (?:allocate|load).*gpu/i],
  ['permission-denied', /permission denied|access is denied|operation not permitted/i],
  ['executable-incompatible', /exec format error|not a valid win32 application|bad cpu type/i],
  ['model-unavailable', /model[^\n]{0,160}(?:not found|does not exist)|could not (?:find|open) model|failed to open model/i],
  ['context-limit', /context (?:length|size).*(?:exceed|too (?:large|small))|input.*(?:too long|exceeds.*context)/i],
  ['model-load-failed', /failed to load model|error loading model|unable to load model|invalid (?:model|gguf)/i],
  ['runner-terminated', /runner process.*(?:terminated|exited|failed)|llama runner.*(?:terminated|exited|failed)|signal: (?:aborted|killed)|\bsig(?:abrt|kill|segv)\b/i],
  ['storage-failed', /no space left on device|input\/output error|read-only file system/i],
];
function classify(value) {
  const text = String(value).replace(/\u001b\[[0-?]*[ -/]*[@-~]/g, '');
  return categories.find(([, pattern]) => pattern.test(text))?.[0] || 'unclassified';
}
export function embeddingStderrDiagnostics() {
  let tail = Buffer.alloc(0);
  return {
    push(chunk) {
      const bytes = Buffer.isBuffer(chunk) ? chunk : Buffer.from(String(chunk));
      tail = Buffer.concat([tail, bytes.subarray(Math.max(0, bytes.length - LIMIT))]).subarray(-LIMIT);
    },
    category() { return classify(tail.toString('utf8')); },
  };
}
async function boundedBody(response) {
  if (!response.body) return '';
  const reader = response.body.getReader();
  const parts = [];
  let size = 0;
  try {
    while (size < LIMIT) {
      const {value, done} = await reader.read();
      if (done) break;
      const bytes = value.subarray(0, LIMIT - size);
      parts.push(bytes);
      size += bytes.length;
    }
  } catch {
    // Keep the HTTP status even when a server fails during its error response.
  } finally {
    try { await reader.cancel(); } catch {}
  }
  return Buffer.concat(parts, size).toString('utf8');
}
export async function embeddingHTTPError(response, route, stderr) {
  const raw = await boundedBody(response);
  let provider = '';
  try {
    const body = JSON.parse(raw);
    if (typeof body?.error === 'string') provider = body.error;
  } catch {
    // Non-JSON errors may still contain a recognizable runtime failure.
    provider = raw;
  }
  const status = Number.isInteger(response.status) && response.status >= 100 && response.status <= 599 ? response.status : 0;
  const phase = route === '/api/embed' ? 'embed' : route === '/api/version' ? 'startup' : 'request';
  const cause = classify(provider);
  const runtime = stderr?.category() || 'unclassified';
  return new Error(`Private embedding service HTTP ${status} [${phase}; cause=${cause}; runtime=${runtime}]`);
}
export function embeddingStartupError(message, stderr) {
  // Callers supply only fixed operation messages, never child error messages.
  const phase = message === 'exited' ? 'exited' : 'timed out';
  return new Error(`Private embedding runtime ${phase} [runtime=${stderr.category()}]`);
}
