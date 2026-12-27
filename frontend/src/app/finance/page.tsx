import { ExpenseLedger } from "@/app/finance/_components/expense-ledger"
import { ReceivablesPanel } from "@/app/finance/_components/receivables-panel"

export default function FinancePage() {
  return (
    <div className="space-y-6">
      <ReceivablesPanel />
      <ExpenseLedger />
    </div>
  )
}
