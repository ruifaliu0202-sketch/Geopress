import type {
  GenerationTrace,
  GenerationTraceStep,
  PerformanceInsightContext,
  PerformanceInsightEvidence,
  PerformanceInsightMetrics,
  PerformanceInsightSignal,
} from './types';

const emptyPerformanceInsightMetrics: PerformanceInsightMetrics = {
  averageViewCount: 0,
  averageImpressionCount: 0,
  averageEngagementCount: 0,
  engagementPerView: 0,
  averageEngagementRate: 0,
};

const emptyPerformanceInsightEvidence: PerformanceInsightEvidence = {
  publishJobIds: [],
  metricIds: [],
  contentVariantIds: [],
  sourceGenerationRequestIds: [],
  retrievedKnowledgeEvidenceIds: [],
};

function normalizePerformanceInsightSignal(signal: PerformanceInsightSignal): PerformanceInsightSignal {
  return {
    ...signal,
    metrics: signal.metrics ?? emptyPerformanceInsightMetrics,
    evidence: signal.evidence ?? emptyPerformanceInsightEvidence,
  };
}

export function emptyPerformanceInsightContext(): PerformanceInsightContext {
  return {
    requested: false,
    decision: 'unavailable',
    reason: 'legacy_trace',
    contextVersion: '',
    generatedAt: '',
    target: {
      platformId: '',
      publishFormatId: '',
      mediaAccountId: '',
      skillPackageVersionId: '',
      knowledgeEvidenceIds: [],
    },
    selectedAggregateKeys: [],
    signals: [],
    guidance: [],
    serializedBytes: 0,
  };
}

export function normalizePerformanceInsightContext(
  context?: PerformanceInsightContext | null,
): PerformanceInsightContext {
  const fallback = emptyPerformanceInsightContext();
  if (!context) {
    return fallback;
  }
  return {
    ...fallback,
    ...context,
    target: {
      ...fallback.target,
      ...context.target,
      knowledgeEvidenceIds: context.target?.knowledgeEvidenceIds ?? [],
    },
    selectedAggregateKeys: context.selectedAggregateKeys ?? [],
    signals: (context.signals ?? []).map(normalizePerformanceInsightSignal),
    guidance: context.guidance ?? [],
  };
}

export function normalizeGenerationTraceStep(step: GenerationTraceStep): GenerationTraceStep {
  return {
    ...step,
    details: step.details ?? [],
    warnings: step.warnings ?? [],
    performanceInsights: step.performanceInsights
      ? normalizePerformanceInsightContext(step.performanceInsights)
      : undefined,
  };
}

export function normalizeGenerationTrace(trace?: GenerationTrace | null): GenerationTrace {
  const steps = (trace?.steps ?? []).map(normalizeGenerationTraceStep);
  const stepPerformanceInsights = steps.find((step) => step.performanceInsights)?.performanceInsights;
  return {
    subscriptionTier: trace?.subscriptionTier ?? '',
    pipeline: trace?.pipeline ?? { inputAnalysis: false, contentPlan: false, qualityCheck: false, rewriteRounds: 0 },
    steps,
    warnings: trace?.warnings ?? [],
    retrievedKnowledgeIds: trace?.retrievedKnowledgeIds ?? [],
    performanceInsights: normalizePerformanceInsightContext(trace?.performanceInsights ?? stepPerformanceInsights),
  };
}
