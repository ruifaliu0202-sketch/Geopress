import type { AIThinkingState } from './aiThinkingModel';
import { generationTraceSubtitle, traceStepsToThinkingSteps } from './aiThinkingModel';
import { WorkflowDrawer } from './WorkflowDrawer';
import { Button } from '@mui/material';
import StopCircleOutlinedIcon from '@mui/icons-material/StopCircleOutlined';

export function AIThinkingOverlay({
  state,
  onClose,
  onCancel,
  canceling = false,
}: {
  state: AIThinkingState;
  onClose: () => void;
  onCancel?: () => void;
  canceling?: boolean;
}) {
  const steps = state.trace ? traceStepsToThinkingSteps(state.trace.steps) : state.steps;
  const warnings = state.trace?.warnings ?? [];
  return (
    <WorkflowDrawer
      state={{
        open: state.open,
        blocking: state.blocking,
        title: state.title || 'AI Thinking',
        subtitle: state.subtitle || (state.trace ? generationTraceSubtitle(state.trace, steps.length) : '等待 AI 执行'),
        steps,
        warnings,
      }}
      onClose={onClose}
      emptyText="AI 执行时会显示当前链路、阶段状态和边界提示。"
    >
      {onCancel && (
        <Button color="error" variant="outlined" startIcon={<StopCircleOutlinedIcon />} onClick={onCancel} disabled={canceling}>
          {canceling ? '正在取消' : '取消生成'}
        </Button>
      )}
    </WorkflowDrawer>
  );
}
