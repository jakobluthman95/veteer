import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

export function FinishedReviewDot() {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="bg-success size-2 shrink-0 rounded-full">
          <span className="sr-only">, agent review finished</span>
        </span>
      </TooltipTrigger>
      <TooltipContent side="right">An agent finished its review</TooltipContent>
    </Tooltip>
  );
}
