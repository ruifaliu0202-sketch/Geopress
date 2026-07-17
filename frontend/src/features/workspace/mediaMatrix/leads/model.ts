import type { LeadStage } from './types';

export const leadStages: Array<{ value: LeadStage; label: string }> = [
  { value: 'new', label: '新线索' },
  { value: 'qualified', label: '已确认' },
  { value: 'contacted', label: '已联系' },
  { value: 'opportunity', label: '商机' },
  { value: 'converted', label: '已转化' },
  { value: 'closed_lost', label: '已关闭' },
  { value: 'disqualified', label: '不符合' },
];

export function leadStageLabel(stage: LeadStage) {
  return leadStages.find((item) => item.value === stage)?.label ?? stage;
}

export function leadNextStages(stage: LeadStage): LeadStage[] {
  switch (stage) {
    case 'new': return ['qualified', 'disqualified'];
    case 'qualified': return ['contacted', 'disqualified'];
    case 'contacted': return ['opportunity', 'closed_lost'];
    case 'opportunity': return ['converted', 'closed_lost'];
    case 'closed_lost':
    case 'disqualified': return ['qualified'];
    default: return [];
  }
}
