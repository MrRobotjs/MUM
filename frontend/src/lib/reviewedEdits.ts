import type { EditIntent, EditReceipt } from './editOperations';

export type ReviewedEdit = { label: string; ids: string[]; intent: EditIntent };
export type ReviewedEditResult = { request: ReviewedEdit; status: 'not_started' | 'completed' | 'failed' | 'uncertain'; receipt?: EditReceipt; message?: string };

type EditClient = {
  prepare(ids: string[], intent: EditIntent): Promise<EditReceipt>;
  execute(receipt: EditReceipt): Promise<EditReceipt>;
  read(id: string): Promise<EditReceipt>;
};

// Each operation is dispatched once. Stop when a result needs attention so
// later actions cannot compound a partial or uncertain change. A prepared
// operation with warnings is sent only once confirm accepts them; declining
// sends nothing.
export async function runReviewedEdits(client: EditClient, requests: ReviewedEdit[], onPrepared: (receipt: EditReceipt) => void, deadlineMs = 120000, confirm?: (receipt: EditReceipt) => boolean | Promise<boolean>): Promise<ReviewedEditResult[]> {
  const results: ReviewedEditResult[] = requests.map(request => ({ request, status: 'not_started' }));
  for (const [index, request] of requests.entries()) {
    let receipt: EditReceipt | undefined;
    let dispatched = false;
    try {
      receipt = await client.prepare(request.ids, request.intent);
      onPrepared(receipt);
      if (receipt.state === 'prepared' && receipt.summary.pending > 0) {
        if (receipt.warnings.length && confirm && !(await confirm(receipt))) {
          results[index] = { request, status: 'failed', receipt, message: 'Cancelled. Nothing was changed.' };
          break;
        }
        dispatched = true;
        receipt = await client.execute(receipt);
      }
      const deadline = Date.now() + deadlineMs;
      while (receipt.state === 'running' && Date.now() < deadline) {
        await new Promise(resolve => setTimeout(resolve, 500));
        receipt = await client.read(receipt.id);
      }
      if (receipt.state === 'running' || receipt.summary.unknown > 0 || receipt.summary.pending > 0) {
        results[index] = { request, status: 'uncertain', receipt };
        break;
      }
      if (receipt.state === 'needs_review' || receipt.summary.failed > 0 || receipt.summary.skipped > 0) {
        results[index] = { request, status: 'failed', receipt };
        break;
      }
      results[index] = { request, status: 'completed', receipt };
    } catch (error) {
      results[index] = { request, status: dispatched ? 'uncertain' : 'failed', receipt, message: error instanceof Error ? error.message : 'Operation failed' };
      break;
    }
  }
  return results;
}
