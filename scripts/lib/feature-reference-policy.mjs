import { classifyHomeData } from './home-data.mjs'

// Runtime references are portable metadata, not source or acceptance evidence.
// Explicit source anchors are still read and checked by feature-progress.mjs.
export function isHomeOnlyReference(relativePath) {
  const result = classifyHomeData(relativePath)
  return result.home && ['家里数据目录', '测试产物'].includes(result.reason)
}
