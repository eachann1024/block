// Only the shared Markdown coefficients are available here. Slider state stays local.
export default function ({code}) {
  const args = code.trim().split(/\s+/).map(Number);
  if (args.length !== 2 || !args.every(n => Number.isFinite(n) && Math.abs(n) <= 8)) return {};
  const [a, b] = args;
  const y = x => 160 - 16 * (a * x + b);
  let grid = "";
  for (let i = 1; i < 20; i++) grid += `M${32*i} 0v320M0 ${16*i}h640`;
  return {svg: `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="320" viewBox="0 0 640 320">
    <path d="${grid}" stroke="#8192ad" stroke-opacity="0.25"/>
    <path d="M0 160h640M320 0v320" stroke="#64748b"/>
    <path d="M0 ${y(-10)}L640 ${y(10)}" stroke="#477eee" stroke-width="3"/>
    <text x="12" y="24" fill="#64748b">y = ${a}x ${b < 0 ? "−" : "+"} ${Math.abs(b)}</text>
  </svg>`};
}
