import type { ReactNode } from 'react';
import { useCallback, useEffect, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Divider,
  FormControl,
  Grid,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import AutoAwesomeOutlinedIcon from '@mui/icons-material/AutoAwesomeOutlined';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import CheckCircleOutlineIcon from '@mui/icons-material/CheckCircleOutline';
import FactCheckOutlinedIcon from '@mui/icons-material/FactCheckOutlined';
import LibraryBooksOutlinedIcon from '@mui/icons-material/LibraryBooksOutlined';
import PlaylistAddCheckOutlinedIcon from '@mui/icons-material/PlaylistAddCheckOutlined';
import PriceCheckOutlinedIcon from '@mui/icons-material/PriceCheckOutlined';
import {
  createAgencyClientRelation,
  createApprovalWorkflow,
  createBrandAsset,
  createBrandGuardrail,
  createCreatorCampaignBrief,
  createCreatorOrder,
  createCreatorShortlist,
  fetchAgencyClientRelations,
  fetchApprovalTasks,
  fetchApprovalWorkflows,
  fetchBrandAssets,
  fetchBrandGuardrails,
  fetchComplianceChecks,
  fetchCreators,
  fetchCreatorCampaignBriefs,
  fetchCreatorDeliverables,
  fetchCreatorOrders,
  fetchCreatorSettlements,
  fetchCreatorShortlists,
  fetchInstalledSkillPackages,
  fetchReportPackages,
  fetchSkillPackageMarketplace,
  fetchSkillPackageUsage,
  fetchStrategyRecommendations,
  generateReportPackage,
  installSkillPackage,
  processApprovalTask,
  purchaseSkillPackage,
  submitComplianceCheck,
} from '../../api';
import { InfoRow, MetricCard, Section } from '../../components/common';
import type {
  AgencyClientRelation,
  ApprovalTask,
  ApprovalWorkflow,
  BrandAsset,
  BrandGuardrail,
  ComplianceCheck,
  Creator,
  CreatorCampaignBrief,
  CreatorDeliverable,
  CreatorOrder,
  CreatorSettlement,
  CreatorShortlist,
  InstalledSkillPackage,
  ReportPackage,
  SkillPackageMarketplaceItem,
  SkillPackageUsageMetric,
  StrategyRecommendation,
  WorkspaceData,
} from '../../types';
import { formatDate, formatMoney, splitKeywords } from '../../utils/formatters';
import { CampaignWorkbench } from './campaigns/CampaignWorkbench';

type ProductPageProps = {
  token: string;
  workspaceId: string;
  data: WorkspaceData;
  onChanged: () => void;
};

type AsyncState<T> = {
  items: T;
  loading: boolean;
  error: string | null;
};

const emptyState = { loading: false, error: null };

function errorMessage(err: unknown, fallback: string) {
  return err instanceof Error ? err.message : fallback;
}

function statusColor(value: string): 'default' | 'primary' | 'info' | 'success' | 'warning' | 'error' {
  if (['active', 'available', 'verified', 'qualified', 'published', 'completed', 'approved', 'succeeded', 'generated', 'connected', 'paid'].includes(value)) {
    return 'success';
  }
  if (['draft', 'limited', 'watching', 'planned', 'pending', 'queued', 'manual_pending', 'submitted', 'invoiced', 'payable'].includes(value)) {
    return 'warning';
  }
  if (['unavailable', 'failed', 'rejected', 'canceled', 'archived', 'disputed'].includes(value)) {
    return value === 'failed' || value === 'rejected' ? 'error' : 'default';
  }
  return 'info';
}

function LoadingRow({ label }: { label: string }) {
  return (
    <Stack direction="row" spacing={1.25} alignItems="center" sx={{ minHeight: 72, py: 1 }}>
      <CircularProgress size={20} />
      <Typography color="text.secondary">{label}</Typography>
    </Stack>
  );
}

function EmptyText({ children }: { children: string }) {
  return (
    <Box
      sx={{
        minHeight: 72,
        display: 'flex',
        alignItems: 'center',
        border: '1px dashed',
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'action.hover',
        px: 2,
        py: 1.5,
        width: '100%',
        boxSizing: 'border-box',
      }}
    >
      <Typography color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
        {children}
      </Typography>
    </Box>
  );
}

function ProductTable({
  children,
  minWidth = 760,
  size = 'medium',
}: {
  children: ReactNode;
  minWidth?: number;
  size?: 'small' | 'medium';
}) {
  return (
    <TableContainer sx={{ width: '100%', overflowX: 'auto', WebkitOverflowScrolling: 'touch' }}>
      <Table
        size={size}
        sx={{
          minWidth,
          '& .MuiTableCell-root': {
            verticalAlign: 'top',
            overflowWrap: 'anywhere',
          },
          '& .MuiTableCell-head': {
            whiteSpace: 'nowrap',
          },
        }}
      >
        {children}
      </Table>
    </TableContainer>
  );
}

const wrappingTextSx = {
  minWidth: 0,
  overflowWrap: 'anywhere',
};

const secondaryTextSx = {
  ...wrappingTextSx,
  display: '-webkit-box',
  WebkitBoxOrient: 'vertical',
  WebkitLineClamp: 2,
  overflow: 'hidden',
} as const;

type ChipColor = 'default' | 'primary' | 'info' | 'success' | 'warning' | 'error';
type SignalSeverity = 'success' | 'info' | 'warning' | 'error';

type ProductSignal = {
  title: string;
  detail: string;
  severity?: SignalSeverity;
};

type SummaryChip = {
  label: string;
  color?: ChipColor;
};

function SummaryTile({
  label,
  value,
  helper,
  chips = [],
}: {
  label: string;
  value: ReactNode;
  helper: string;
  chips?: SummaryChip[];
}) {
  return (
    <Box
      sx={{
        height: '100%',
        minHeight: 128,
        border: '1px solid',
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'background.paper',
        p: 1.5,
      }}
    >
      <Stack spacing={1} sx={{ minWidth: 0 }}>
        <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
          {label}
        </Typography>
        <Typography variant="h3" sx={wrappingTextSx}>
          {value}
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
          {helper}
        </Typography>
        {chips.length > 0 && (
          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
            {chips.map((chip) => (
              <Chip key={chip.label} size="small" label={chip.label} color={chip.color ?? 'default'} variant="outlined" />
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  );
}

function SignalPanel({ signals, emptyText }: { signals: ProductSignal[]; emptyText: string }) {
  if (signals.length === 0) {
    return <Alert severity="success">{emptyText}</Alert>;
  }
  return (
    <Stack spacing={1}>
      {signals.map((signal) => (
        <Alert key={`${signal.title}:${signal.detail}`} severity={signal.severity ?? 'info'} sx={{ alignItems: 'flex-start' }}>
          <Typography fontWeight={700} sx={wrappingTextSx}>
            {signal.title}
          </Typography>
          <Typography variant="body2" sx={wrappingTextSx}>
            {signal.detail}
          </Typography>
        </Alert>
      ))}
    </Stack>
  );
}

function includesSearch(value: string, query: string) {
  return value.toLowerCase().includes(query.trim().toLowerCase());
}

function countItems<T>(items: T[], predicate: (item: T) => boolean) {
  return items.filter(predicate).length;
}

function commaValue(value: string) {
  return splitKeywords(value);
}

function todayInputValue() {
  return new Date().toISOString().slice(0, 10);
}

function nextMonthInputValue() {
  const value = new Date();
  value.setMonth(value.getMonth() + 1);
  return value.toISOString().slice(0, 10);
}

export function CampaignsView(props: ProductPageProps) {
  return <CampaignWorkbench {...props} />;
}

function creatorAvailabilityLabel(value: string) {
  const labels: Record<string, string> = {
    available: '可合作',
    limited: '档期有限',
    unavailable: '暂不可约',
  };
  return labels[value] ?? value;
}

function creatorVerificationLabel(value: string) {
  const labels: Record<string, string> = {
    verified: '已认证',
    pending: '待认证',
    unverified: '未认证',
    rejected: '认证拒绝',
  };
  return labels[value] ?? value;
}

function brandSafetyLabel(value: string) {
  const labels: Record<string, string> = {
    high: '高风险',
    medium: '中风险',
    low: '低风险',
  };
  return labels[value] ?? (value || '-');
}

function creatorNameById(creators: Creator[], creatorId: string) {
  return creators.find((creator) => creator.id === creatorId)?.displayName ?? creatorId;
}

function creatorPipelineSignals({
  creators,
  shortlists,
  briefs,
  orders,
  deliverables,
  settlements,
}: {
  creators: Creator[];
  shortlists: CreatorShortlist[];
  briefs: CreatorCampaignBrief[];
  orders: CreatorOrder[];
  deliverables: CreatorDeliverable[];
  settlements: CreatorSettlement[];
}): ProductSignal[] {
  const activeBriefs = countItems(briefs, (brief) => brief.status === 'active');
  const openOrders = countItems(orders, (order) => !['completed', 'canceled', 'disputed'].includes(order.status));
  const pendingDeliverables = countItems(deliverables, (item) => ['submitted', 'revision_requested'].includes(item.status));
  const unpaidSettlements = countItems(settlements, (item) => item.status !== 'paid' && item.status !== 'canceled');
  const signals: ProductSignal[] = [];

  if (creators.length === 0) {
    signals.push({
      title: '达人库为空',
      detail: '需要先沉淀可合作达人，后续候选筛选、邀约 Brief 和订单履约才有对象。',
      severity: 'warning',
    });
  }
  if (creators.length > 0 && shortlists.length === 0) {
    signals.push({
      title: '还没有候选池',
      detail: '先按领域、档期和品牌安全筛选达人，将匹配对象加入候选池，再进入邀约 Brief。',
      severity: 'info',
    });
  }
  if (shortlists.length > 0 && activeBriefs === 0) {
    signals.push({
      title: '候选已就绪，缺少有效 Brief',
      detail: '创建邀约 Brief 后，订单会继承交付要求、披露要求和授权范围，便于后续审核与结算。',
      severity: 'warning',
    });
  }
  if (activeBriefs > 0 && orders.length === 0) {
    signals.push({
      title: 'Brief 已创建，等待下单',
      detail: '选择候选达人并下合作单，把合作从邀约推进到履约跟进。',
      severity: 'info',
    });
  }
  if (openOrders > 0 && deliverables.length === 0) {
    signals.push({
      title: '订单履约中，等待交付',
      detail: '已有合作单但暂无交付物，运营侧需要跟进初稿、修订和发布证明。',
      severity: 'warning',
    });
  }
  if (pendingDeliverables > 0) {
    signals.push({
      title: `${pendingDeliverables} 个交付物待处理`,
      detail: '请完成内容审核、修订意见或发布证明归档，再推进到结算。',
      severity: 'warning',
    });
  }
  if (unpaidSettlements > 0) {
    signals.push({
      title: `${unpaidSettlements} 笔结算待处理`,
      detail: '存在待开票、可付款或争议中的结算记录，需要财务跟进。',
      severity: 'warning',
    });
  }

  return signals.slice(0, 4);
}

export function CreatorsView({ token, workspaceId }: ProductPageProps) {
  const [state, setState] = useState<
    AsyncState<{
      creators: Creator[];
      shortlists: CreatorShortlist[];
      briefs: CreatorCampaignBrief[];
      orders: CreatorOrder[];
      deliverables: CreatorDeliverable[];
      settlements: CreatorSettlement[];
    }>
  >({
    ...emptyState,
    items: { creators: [], shortlists: [], briefs: [], orders: [], deliverables: [], settlements: [] },
  });
  const [selectedCreatorId, setSelectedCreatorId] = useState('');
  const [creatorSearch, setCreatorSearch] = useState('');
  const [verticalFilter, setVerticalFilter] = useState('all');
  const [availabilityFilter, setAvailabilityFilter] = useState('all');
  const [shortlistFilter, setShortlistFilter] = useState('all');
  const [briefForm, setBriefForm] = useState({ title: '', objective: '', budgetCents: '100000' });
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(async () => {
    setState((current) => ({ ...current, loading: true, error: null }));
    try {
      const [creators, shortlists, briefs, orders, deliverables, settlements] = await Promise.all([
        fetchCreators(token, workspaceId),
        fetchCreatorShortlists(token, workspaceId),
        fetchCreatorCampaignBriefs(token, workspaceId),
        fetchCreatorOrders(token, workspaceId),
        fetchCreatorDeliverables(token, workspaceId),
        fetchCreatorSettlements(token, workspaceId),
      ]);
      setState({ items: { creators, shortlists, briefs, orders, deliverables, settlements }, loading: false, error: null });
      setSelectedCreatorId((current) => current || creators[0]?.id || '');
    } catch (err) {
      setState((current) => ({ ...current, loading: false, error: errorMessage(err, '达人合作数据加载失败') }));
    }
  }, [token, workspaceId]);

  useEffect(() => {
    void load();
  }, [load]);

  const selectedCreator = state.items.creators.find((item) => item.id === selectedCreatorId) ?? null;
  const creatorVerticals = Array.from(new Set(state.items.creators.flatMap((creator) => creator.verticals).filter(Boolean))).sort();
  const shortlistedCreatorIds = new Set(state.items.shortlists.map((item) => item.creatorId));
  const filteredCreators = state.items.creators.filter((creator) => {
    const searchOK =
      creatorSearch.trim() === '' ||
      includesSearch(`${creator.displayName} ${creator.bio} ${creator.verticals.join(' ')} ${creator.brandSafetyLevel}`, creatorSearch);
    const verticalOK = verticalFilter === 'all' || creator.verticals.includes(verticalFilter);
    const availabilityOK = availabilityFilter === 'all' || creator.availabilityStatus === availabilityFilter;
    const shortlistOK =
      shortlistFilter === 'all' ||
      (shortlistFilter === 'shortlisted' && shortlistedCreatorIds.has(creator.id)) ||
      (shortlistFilter === 'not_shortlisted' && !shortlistedCreatorIds.has(creator.id));
    return searchOK && verticalOK && availabilityOK && shortlistOK;
  });
  const activeBriefs = state.items.briefs.filter((brief) => brief.status === 'active');
  const latestBrief = activeBriefs[0] ?? state.items.briefs[0];
  const selectedShortlist = selectedCreator ? state.items.shortlists.find((item) => item.creatorId === selectedCreator.id) : undefined;
  const selectedOrders = selectedCreator ? state.items.orders.filter((order) => order.creatorId === selectedCreator.id) : [];
  const selectedDeliverables = selectedCreator ? state.items.deliverables.filter((item) => item.creatorId === selectedCreator.id) : [];
  const selectedSettlements = selectedCreator ? state.items.settlements.filter((item) => item.creatorId === selectedCreator.id) : [];
  const creatorSignals = creatorPipelineSignals(state.items);
  const pipelineSteps: Array<{ label: string; value: number; helper: string; color: ChipColor }> = [
    {
      label: '筛选候选',
      value: state.items.shortlists.length,
      helper: `${filteredCreators.length} 个达人符合当前筛选，${state.items.shortlists.filter((item) => item.qualificationStatus === 'qualified').length} 个已合格。`,
      color: state.items.shortlists.length > 0 ? 'success' : 'warning',
    },
    {
      label: '生成邀约/Brief',
      value: state.items.briefs.length,
      helper: `${activeBriefs.length} 个有效 Brief，可用于创建合作单。`,
      color: activeBriefs.length > 0 ? 'success' : 'warning',
    },
    {
      label: '订单履约',
      value: state.items.orders.length,
      helper: `${state.items.orders.filter((order) => !['completed', 'canceled', 'disputed'].includes(order.status)).length} 个订单正在推进。`,
      color: state.items.orders.length > 0 ? 'success' : 'info',
    },
    {
      label: '交付/结算',
      value: state.items.deliverables.length + state.items.settlements.length,
      helper: `${state.items.deliverables.length} 个交付物，${state.items.settlements.filter((item) => item.status !== 'paid').length} 笔待结算。`,
      color: state.items.settlements.some((item) => item.status !== 'paid') ? 'warning' : 'success',
    },
  ];

  const addShortlist = async (creator: Creator) => {
    setSubmitting(true);
    setState((current) => ({ ...current, error: null }));
    try {
      await createCreatorShortlist(token, workspaceId, {
        creatorId: creator.id,
        name: '默认候选池',
        fitScore: 80,
        qualificationStatus: 'qualified',
        brandSafetyLevel: creator.brandSafetyLevel || 'medium',
      });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '加入候选失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  const createBrief = async () => {
    if (!briefForm.title.trim()) {
      setState((current) => ({ ...current, error: '请填写 brief 标题' }));
      return;
    }
    setSubmitting(true);
    try {
      await createCreatorCampaignBrief(token, workspaceId, {
        title: briefForm.title.trim(),
        objective: briefForm.objective.trim(),
        platformTargets: ['小红书'],
        deliverableRequirements: ['1 篇图文笔记'],
        disclosureRequirements: ['正文需明确品牌合作'],
        prohibitedClaims: ['不得承诺增长效果'],
        authorizationScope: '达人自行发布，品牌不得登录达人账号',
        contentUsageRights: '品牌可在自有渠道二次使用 90 天',
        budgetCents: Number(briefForm.budgetCents || 0),
        currency: 'CNY',
        status: 'active',
      });
      setBriefForm({ title: '', objective: '', budgetCents: '100000' });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, 'Brief 创建失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  const createOrder = async () => {
    const brief = latestBrief;
    if (!selectedCreator || !brief) {
      setState((current) => ({ ...current, error: '请先选择达人并创建 brief' }));
      return;
    }
    setSubmitting(true);
    try {
      await createCreatorOrder(token, workspaceId, {
        briefId: brief.id,
        creatorId: selectedCreator.id,
        depositCents: Math.round(brief.budgetCents * 0.3),
        lastMessage: '请按 brief 提交初稿',
      });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '订单创建失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Stack spacing={3}>
      <Grid container spacing={2}>
        <MetricCard label="达人库" value={state.items.creators.length} helper="可合作达人资源" />
        <MetricCard label="候选" value={state.items.shortlists.length} helper="已加入工作区候选池" />
        <MetricCard label="订单" value={state.items.orders.length} helper="合作履约记录" />
        <MetricCard label="待结算" value={state.items.settlements.filter((item) => item.status !== 'paid').length} helper="财务待处理" />
      </Grid>
      {state.error && <Alert severity="error">{state.error}</Alert>}

      <Section title="合作业务路径">
        <Stack spacing={2}>
          <Grid container spacing={1.5}>
            {pipelineSteps.map((step) => (
              <Grid key={step.label} size={{ xs: 12, md: 6, xl: 3 }}>
                <SummaryTile
                  label={step.label}
                  value={step.value}
                  helper={step.helper}
                  chips={[{ label: step.value > 0 ? '已启动' : '待推进', color: step.color }]}
                />
              </Grid>
            ))}
          </Grid>
          <SignalPanel signals={creatorSignals} emptyText="达人合作已覆盖候选、Brief、订单、交付和结算，可继续按阶段推进。" />
        </Stack>
      </Section>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, lg: 8 }}>
          <Section
            title="筛选候选达人"
            action={
              <Button startIcon={<AutorenewIcon />} onClick={load} disabled={state.loading}>
                刷新
              </Button>
            }
          >
            {state.loading ? (
              <LoadingRow label="正在加载达人库" />
            ) : state.items.creators.length === 0 ? (
              <EmptyText>暂无达人数据</EmptyText>
            ) : (
              <Stack spacing={2}>
                <Grid container spacing={1.25}>
                  <Grid size={{ xs: 12, md: 5 }}>
                    <TextField
                      fullWidth
                      size="small"
                      label="搜索达人、简介、领域"
                      value={creatorSearch}
                      onChange={(event) => setCreatorSearch(event.target.value)}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 4, md: 2.4 }}>
                    <FormControl fullWidth size="small">
                      <InputLabel>领域</InputLabel>
                      <Select label="领域" value={verticalFilter} onChange={(event) => setVerticalFilter(String(event.target.value))}>
                        <MenuItem value="all">全部领域</MenuItem>
                        {creatorVerticals.map((vertical) => (
                          <MenuItem key={vertical} value={vertical}>
                            {vertical}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </Grid>
                  <Grid size={{ xs: 12, sm: 4, md: 2.3 }}>
                    <FormControl fullWidth size="small">
                      <InputLabel>档期</InputLabel>
                      <Select label="档期" value={availabilityFilter} onChange={(event) => setAvailabilityFilter(String(event.target.value))}>
                        <MenuItem value="all">全部档期</MenuItem>
                        <MenuItem value="available">可合作</MenuItem>
                        <MenuItem value="limited">档期有限</MenuItem>
                        <MenuItem value="unavailable">暂不可约</MenuItem>
                      </Select>
                    </FormControl>
                  </Grid>
                  <Grid size={{ xs: 12, sm: 4, md: 2.3 }}>
                    <FormControl fullWidth size="small">
                      <InputLabel>候选</InputLabel>
                      <Select label="候选" value={shortlistFilter} onChange={(event) => setShortlistFilter(String(event.target.value))}>
                        <MenuItem value="all">全部</MenuItem>
                        <MenuItem value="shortlisted">已入池</MenuItem>
                        <MenuItem value="not_shortlisted">未入池</MenuItem>
                      </Select>
                    </FormControl>
                  </Grid>
                </Grid>

                <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                  <Chip size="small" label={`符合筛选 ${filteredCreators.length}`} color="info" variant="outlined" />
                  <Chip size="small" label={`候选池 ${state.items.shortlists.length}`} color={state.items.shortlists.length > 0 ? 'success' : 'default'} variant="outlined" />
                  <Chip size="small" label={`可合作 ${state.items.creators.filter((creator) => creator.availabilityStatus === 'available').length}`} variant="outlined" />
                  <Chip size="small" label={`高风险 ${state.items.creators.filter((creator) => creator.brandSafetyLevel === 'high').length}`} color="warning" variant="outlined" />
                </Stack>

                {filteredCreators.length === 0 ? (
                  <EmptyText>当前筛选条件下没有达人。请放宽领域、档期或候选状态筛选。</EmptyText>
                ) : (
                  <ProductTable minWidth={920}>
                    <TableHead>
                      <TableRow>
                        <TableCell>达人</TableCell>
                        <TableCell>领域 / 安全</TableCell>
                        <TableCell>报价</TableCell>
                        <TableCell>候选阶段</TableCell>
                        <TableCell>合作状态</TableCell>
                        <TableCell align="right">操作</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {filteredCreators.map((creator) => {
                        const shortlist = state.items.shortlists.find((item) => item.creatorId === creator.id);
                        return (
                          <TableRow
                            key={creator.id}
                            hover
                            selected={creator.id === selectedCreatorId}
                            onClick={() => setSelectedCreatorId(creator.id)}
                            sx={{ cursor: 'pointer' }}
                          >
                            <TableCell sx={{ minWidth: 220 }}>
                              <Typography fontWeight={700} sx={wrappingTextSx}>
                                {creator.displayName}
                              </Typography>
                              <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                                {creator.bio || creator.collaborationPolicy || '-'}
                              </Typography>
                            </TableCell>
                            <TableCell sx={{ minWidth: 160 }}>
                              <Typography variant="body2" fontWeight={700} sx={wrappingTextSx}>
                                {creator.verticals.join(', ') || '-'}
                              </Typography>
                              <Chip
                                size="small"
                                label={brandSafetyLabel(creator.brandSafetyLevel)}
                                color={creator.brandSafetyLevel === 'high' ? 'warning' : statusColor(creator.brandSafetyLevel)}
                                variant="outlined"
                                sx={{ mt: 0.75 }}
                              />
                            </TableCell>
                            <TableCell sx={{ minWidth: 120 }}>{formatMoney(creator.basePriceCents, creator.currency)}</TableCell>
                            <TableCell sx={{ minWidth: 150 }}>
                              {shortlist ? (
                                <Stack spacing={0.5} alignItems="flex-start">
                                  <Chip size="small" label={shortlist.qualificationStatus} color={statusColor(shortlist.qualificationStatus)} />
                                  <Typography variant="body2" color="text.secondary">
                                    匹配 {shortlist.fitScore}
                                  </Typography>
                                </Stack>
                              ) : (
                                <Chip size="small" label="未入池" variant="outlined" />
                              )}
                            </TableCell>
                            <TableCell sx={{ minWidth: 160 }}>
                              <Stack spacing={0.75} alignItems="flex-start">
                                <Chip size="small" label={creatorVerificationLabel(creator.verificationState)} color={statusColor(creator.verificationState)} />
                                <Chip size="small" label={creatorAvailabilityLabel(creator.availabilityStatus)} color={statusColor(creator.availabilityStatus)} variant="outlined" />
                              </Stack>
                            </TableCell>
                            <TableCell align="right" sx={{ minWidth: 120 }}>
                              <Button
                                size="small"
                                onClick={(event) => {
                                  event.stopPropagation();
                                  void addShortlist(creator);
                                }}
                                disabled={submitting || Boolean(shortlist)}
                                sx={{ whiteSpace: 'nowrap' }}
                              >
                                {shortlist ? '已入池' : '加候选'}
                              </Button>
                            </TableCell>
                          </TableRow>
                        );
                      })}
                    </TableBody>
                  </ProductTable>
                )}
              </Stack>
            )}
          </Section>
        </Grid>
        <Grid size={{ xs: 12, lg: 4 }}>
          <Section title="邀约 Brief / 下合作单">
            <Stack spacing={1.5}>
              <InfoRow label="当前达人" value={selectedCreator?.displayName ?? '-'} />
              <InfoRow label="候选阶段" value={selectedShortlist ? `${selectedShortlist.qualificationStatus} / 匹配 ${selectedShortlist.fitScore}` : '未入候选池'} />
              <InfoRow label="可用 Brief" value={latestBrief ? `${latestBrief.title} / ${formatMoney(latestBrief.budgetCents, latestBrief.currency)}` : '请先创建 Brief'} />
              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                <Chip size="small" label={`订单 ${selectedOrders.length}`} variant="outlined" />
                <Chip size="small" label={`交付 ${selectedDeliverables.length}`} variant="outlined" />
                <Chip size="small" label={`结算 ${selectedSettlements.length}`} variant="outlined" />
              </Stack>
              <TextField size="small" label="Brief 标题" value={briefForm.title} onChange={(event) => setBriefForm((current) => ({ ...current, title: event.target.value }))} />
              <TextField size="small" label="目标" value={briefForm.objective} onChange={(event) => setBriefForm((current) => ({ ...current, objective: event.target.value }))} multiline minRows={2} />
              <TextField size="small" label="预算分" type="number" value={briefForm.budgetCents} onChange={(event) => setBriefForm((current) => ({ ...current, budgetCents: event.target.value }))} />
              <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                Brief 会写入平台目标、交付要求、广告披露、禁用承诺和内容授权范围，合作单会沿用这些约束进入履约。
              </Typography>
              <Button startIcon={<LibraryBooksOutlinedIcon />} variant="outlined" onClick={createBrief} disabled={submitting}>
                创建 Brief
              </Button>
              <Button startIcon={<PriceCheckOutlinedIcon />} variant="contained" onClick={createOrder} disabled={submitting || !selectedCreator || !latestBrief}>
                下合作单
              </Button>
            </Stack>
          </Section>
        </Grid>
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Section title="订单履约">
            {state.items.orders.length === 0 ? (
              <EmptyText>暂无订单。候选达人和 Brief 准备好后，可从右侧动作区创建合作单。</EmptyText>
            ) : (
              <ProductTable minWidth={760}>
                <TableHead>
                  <TableRow>
                    <TableCell>达人</TableCell>
                    <TableCell>Brief</TableCell>
                    <TableCell>状态</TableCell>
                    <TableCell>金额</TableCell>
                    <TableCell>消息</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {state.items.orders.map((order) => (
                    <TableRow key={order.id} hover>
                      <TableCell sx={{ minWidth: 160 }}>
                        {creatorNameById(state.items.creators, order.creatorId)}
                      </TableCell>
                      <TableCell sx={{ minWidth: 170 }}>
                        <Typography variant="body2" fontWeight={700} sx={wrappingTextSx}>
                          {state.items.briefs.find((brief) => brief.id === order.briefId)?.title ?? order.briefId}
                        </Typography>
                        <Typography variant="body2" color="text.secondary">
                          押金 {formatMoney(order.depositCents, order.currency)}
                        </Typography>
                      </TableCell>
                      <TableCell>
                        <Chip size="small" label={order.status} color={statusColor(order.status)} />
                      </TableCell>
                      <TableCell>{formatMoney(order.priceCents, order.currency)}</TableCell>
                      <TableCell sx={{ minWidth: 180 }}>{order.lastMessage || '-'}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </ProductTable>
            )}
          </Section>
        </Grid>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Section title="交付与结算">
            <Stack spacing={2}>
              {state.items.deliverables.length === 0 ? (
                <EmptyText>暂无交付物。订单进入执行后，应跟进初稿、修订、审核结果和发布证明。</EmptyText>
              ) : (
                <ProductTable minWidth={680} size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>交付物</TableCell>
                      <TableCell>达人</TableCell>
                      <TableCell>状态</TableCell>
                      <TableCell>证明</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {state.items.deliverables.map((item) => (
                      <TableRow key={item.id} hover>
                        <TableCell sx={{ minWidth: 190 }}>
                          <Typography fontWeight={700} sx={secondaryTextSx}>
                            {item.title || item.id}
                          </Typography>
                          <Typography variant="body2" color="text.secondary">
                            v{item.revision} / {item.type || 'content'}
                          </Typography>
                        </TableCell>
                        <TableCell sx={{ minWidth: 120 }}>{creatorNameById(state.items.creators, item.creatorId)}</TableCell>
                        <TableCell>
                          <Chip size="small" label={item.status} color={statusColor(item.status)} />
                        </TableCell>
                        <TableCell sx={{ minWidth: 140 }}>
                          <Typography variant="body2" sx={wrappingTextSx}>
                            {item.publicationProofUrl || item.externalUrl || item.publicationProofNote || '-'}
                          </Typography>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </ProductTable>
              )}
              <Divider />
              {state.items.settlements.length === 0 ? (
                <EmptyText>暂无结算记录。交付审核或发布完成后，结算会用于跟踪押金、服务费和达人应付金额。</EmptyText>
              ) : (
                <Stack spacing={1}>
                  {state.items.settlements.map((item) => (
                    <Box key={item.id} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
                      <Stack spacing={0.75} sx={{ minWidth: 0 }}>
                        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                          <Chip size="small" label={item.status} color={statusColor(item.status)} />
                          <Chip size="small" label={creatorNameById(state.items.creators, item.creatorId)} variant="outlined" />
                        </Stack>
                        <InfoRow label="达人应付" value={formatMoney(item.creatorPayoutCents, item.currency)} />
                        <InfoRow label="订单/到期" value={`${item.orderId} / ${item.dueAt ? formatDate(item.dueAt) : '-'}`} />
                      </Stack>
                    </Box>
                  ))}
                </Stack>
              )}
            </Stack>
          </Section>
        </Grid>
      </Grid>
    </Stack>
  );
}

function skillUsageCount(usage: SkillPackageUsageMetric[], packageId: string, metricType?: SkillPackageUsageMetric['metricType']) {
  return usage
    .filter((item) => item.packageId === packageId && (!metricType || item.metricType === metricType))
    .reduce((sum, item) => sum + item.count, 0);
}

function skillMetricLabel(value: string) {
  const labels: Record<string, string> = {
    generation: 'AI 创作',
    formatting: '格式化',
    qa: '质量检查',
    publish_prep: '发布准备',
  };
  return labels[value] ?? value;
}

function skillInstallLabel(item: SkillPackageMarketplaceItem) {
  if (!item.installed) {
    return '未安装';
  }
  const source = item.entitlement?.source ? ` / ${item.entitlement.source}` : '';
  return `已安装${source}`;
}

function riskLabel(value: string) {
  const labels: Record<string, string> = {
    high: '高风险',
    medium: '中风险',
    low: '低风险',
    none: '无风险',
    unknown: '未知',
  };
  return labels[value] ?? (value || '未知');
}

function riskColor(value: string): 'default' | 'primary' | 'info' | 'success' | 'warning' | 'error' {
  if (value === 'high') {
    return 'error';
  }
  if (value === 'medium') {
    return 'warning';
  }
  if (value === 'low' || value === 'none') {
    return 'success';
  }
  return 'info';
}

function guardrailCategoryLabel(value: string) {
  const labels: Record<string, string> = {
    claim_risk: '功效/承诺',
    forbidden_phrase: '禁用表达',
    disclosure: '广告披露',
    authorization: '授权范围',
    brand_tone: '品牌语气',
  };
  return labels[value] ?? (value || '未分类');
}

function complianceSignals({
  assets,
  guardrails,
  checks,
  tasks,
  reports,
  recommendations,
}: {
  assets: BrandAsset[];
  guardrails: BrandGuardrail[];
  checks: ComplianceCheck[];
  tasks: ApprovalTask[];
  reports: ReportPackage[];
  recommendations: StrategyRecommendation[];
}): ProductSignal[] {
  const pendingTasks = countItems(tasks, (task) => task.status === 'pending');
  const highRiskChecks = countItems(checks, (check) => check.riskLevel === 'high');
  const failedChecks = countItems(checks, (check) => check.status === 'failed');
  const enabledGuardrails = countItems(guardrails, (guardrail) => guardrail.enabled);
  const openRecommendations = countItems(recommendations, (item) => item.status !== 'done' && item.status !== 'applied');
  const signals: ProductSignal[] = [];

  if (assets.length === 0) {
    signals.push({
      title: '缺少品牌资产',
      detail: '请先沉淀禁用词、品牌表达、素材规范或授权边界，否则检查项只能做通用风险判断。',
      severity: 'warning',
    });
  }
  if (assets.length > 0 && enabledGuardrails === 0) {
    signals.push({
      title: '品牌资产尚未转成启用守则',
      detail: '将关键资产配置为守则后，合规检查才能稳定输出风险类别、证据和处理动作。',
      severity: 'warning',
    });
  }
  if (checks.length === 0) {
    signals.push({
      title: '还没有合规检查',
      detail: '提交待发布内容进行检查后，风险分布和报告包才有可引用的合规证据。',
      severity: 'info',
    });
  }
  if (highRiskChecks > 0) {
    signals.push({
      title: `${highRiskChecks} 条高风险检查`,
      detail: '高风险内容应进入品牌或法务复核，确认禁用表达、功效承诺、授权和广告披露。',
      severity: 'error',
    });
  }
  if (failedChecks > 0) {
    signals.push({
      title: `${failedChecks} 条检查执行失败`,
      detail: '失败检查不会进入报告证据，请重新提交或排查检查服务状态。',
      severity: 'warning',
    });
  }
  if (pendingTasks > 0) {
    signals.push({
      title: `${pendingTasks} 个审批任务待处理`,
      detail: '审批未完成的内容不应直接进入发布和报告归档。',
      severity: 'warning',
    });
  }
  if (reports.length === 0) {
    signals.push({
      title: '还没有经营与合规报告',
      detail: '生成报告包后，可把内容交付、合规风险和媒体矩阵指标归档给运营或客户。',
      severity: 'info',
    });
  }
  if (openRecommendations > 0) {
    signals.push({
      title: `${openRecommendations} 条策略建议待处理`,
      detail: '建议项可作为后续优化动作，优先处理高置信度和合规风险相关建议。',
      severity: 'info',
    });
  }

  return signals.slice(0, 5);
}

export function SkillPackagesView({ token, workspaceId }: ProductPageProps) {
  const [state, setState] = useState<
    AsyncState<{
      marketplace: SkillPackageMarketplaceItem[];
      installed: InstalledSkillPackage[];
      usage: SkillPackageUsageMetric[];
    }>
  >({ ...emptyState, items: { marketplace: [], installed: [], usage: [] } });
  const [installingId, setInstallingId] = useState('');
  const [skillSearch, setSkillSearch] = useState('');
  const [categoryFilter, setCategoryFilter] = useState('all');
  const [installFilter, setInstallFilter] = useState('all');

  const load = useCallback(async () => {
    setState((current) => ({ ...current, loading: true, error: null }));
    try {
      const [marketplace, installed, usage] = await Promise.all([
        fetchSkillPackageMarketplace(token, workspaceId),
        fetchInstalledSkillPackages(token, workspaceId),
        fetchSkillPackageUsage(token, workspaceId),
      ]);
      setState({ items: { marketplace, installed, usage }, loading: false, error: null });
    } catch (err) {
      setState((current) => ({ ...current, loading: false, error: errorMessage(err, '技能包数据加载失败') }));
    }
  }, [token, workspaceId]);

  useEffect(() => {
    void load();
  }, [load]);

  const install = async (item: SkillPackageMarketplaceItem, paid: boolean) => {
    setInstallingId(item.package.id);
    setState((current) => ({ ...current, error: null }));
    try {
      if (paid) {
        await purchaseSkillPackage(token, workspaceId, item.package.id, { versionId: item.version?.id });
      } else {
        await installSkillPackage(token, workspaceId, item.package.id, { versionId: item.version?.id });
      }
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '技能包安装失败') }));
    } finally {
      setInstallingId('');
    }
  };

  const categories = Array.from(new Set(state.items.marketplace.map((item) => item.package.category).filter(Boolean))).sort();
  const filteredMarketplace = state.items.marketplace.filter((item) => {
    const queryText = [
      item.package.name,
      item.package.description,
      item.package.category,
      item.package.targetPlatform,
      item.package.targetIndustry,
      item.package.supportedContentFormats.join(' '),
      item.package.authorName,
    ].join(' ');
    const searchOK = skillSearch.trim() === '' || includesSearch(queryText, skillSearch);
    const categoryOK = categoryFilter === 'all' || item.package.category === categoryFilter;
    const installOK =
      installFilter === 'all' ||
      (installFilter === 'installed' && item.installed) ||
      (installFilter === 'not_installed' && !item.installed) ||
      (installFilter === 'free' && item.package.priceCents === 0) ||
      (installFilter === 'paid' && item.package.priceCents > 0);
    return searchOK && categoryOK && installOK;
  });
  const installedPackageIds = new Set(state.items.installed.map((item) => item.entitlement.packageId));
  const totalUsageCount = state.items.usage.reduce((sum, item) => sum + item.count, 0);
  const generationUsageCount = state.items.usage
    .filter((item) => item.metricType === 'generation')
    .reduce((sum, item) => sum + item.count, 0);
  const usageMetricTypes = Array.from(new Set(state.items.usage.map((item) => item.metricType)));

  return (
    <Stack spacing={3}>
      <Grid container spacing={2}>
        <MetricCard label="市场技能包" value={state.items.marketplace.length} helper="平台已发布创作能力" />
        <MetricCard label="已安装" value={state.items.installed.length} helper="当前工作区可用于 AI 生成" />
        <MetricCard label="调用次数" value={totalUsageCount} helper="技能包使用记录" />
        <MetricCard label="AI 创作调用" value={generationUsageCount} helper="接入内容生成链路次数" />
      </Grid>
      {state.error && <Alert severity="error">{state.error}</Alert>}

      <Section title="使用入口">
        <Grid container spacing={1.5}>
          <Grid size={{ xs: 12, md: 4 }}>
            <SummaryTile
              label="AI 创作"
              value={state.items.installed.length > 0 ? '生成弹窗可选' : '先安装技能包'}
              helper="已安装技能包会作为 skillPackageVersionId 进入内容生成请求，用于约束提示词、质量规则和发布准备。"
              chips={[
                { label: `${generationUsageCount} 次创作调用`, color: generationUsageCount > 0 ? 'success' : 'default' },
              ]}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 4 }}>
            <SummaryTile
              label="战役工作流"
              value={state.items.installed.length > 0 ? '可用于内容任务' : '暂无可用能力'}
              helper="战役规划产出的内容任务可以衔接已安装技能包，后续生成正文时复用对应行业、平台和格式规则。"
              chips={[
                { label: `${installedPackageIds.size} 个工作区能力`, color: installedPackageIds.size > 0 ? 'success' : 'warning' },
              ]}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 4 }}>
            <SummaryTile
              label="能力覆盖"
              value={`${categories.length} 类`}
              helper="按分类、平台、行业和内容格式发现能力，安装后才会进入工作区可用范围。"
              chips={usageMetricTypes.map((type) => ({ label: skillMetricLabel(type), color: 'info' as const })).slice(0, 3)}
            />
          </Grid>
        </Grid>
      </Section>

      <Section
        title="创作技能包市场"
        action={
          <Button startIcon={<AutorenewIcon />} onClick={load} disabled={state.loading}>
            刷新
          </Button>
        }
      >
        {state.loading ? (
          <LoadingRow label="正在加载技能包" />
        ) : state.items.marketplace.length === 0 ? (
          <EmptyText>暂无已发布技能包。请在平台后台创建并发布技能包。</EmptyText>
        ) : (
          <Stack spacing={2}>
            <Grid container spacing={1.25}>
              <Grid size={{ xs: 12, md: 5 }}>
                <TextField
                  fullWidth
                  size="small"
                  label="搜索名称、平台、行业、格式"
                  value={skillSearch}
                  onChange={(event) => setSkillSearch(event.target.value)}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6, md: 3.5 }}>
                <FormControl fullWidth size="small">
                  <InputLabel>分类</InputLabel>
                  <Select label="分类" value={categoryFilter} onChange={(event) => setCategoryFilter(String(event.target.value))}>
                    <MenuItem value="all">全部分类</MenuItem>
                    {categories.map((category) => (
                      <MenuItem key={category} value={category}>
                        {category}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6, md: 3.5 }}>
                <FormControl fullWidth size="small">
                  <InputLabel>状态</InputLabel>
                  <Select label="状态" value={installFilter} onChange={(event) => setInstallFilter(String(event.target.value))}>
                    <MenuItem value="all">全部状态</MenuItem>
                    <MenuItem value="installed">已安装</MenuItem>
                    <MenuItem value="not_installed">未安装</MenuItem>
                    <MenuItem value="free">免费</MenuItem>
                    <MenuItem value="paid">付费</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
            </Grid>
            <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
              <Chip size="small" label={`符合筛选 ${filteredMarketplace.length}`} color="info" variant="outlined" />
              <Chip size="small" label={`已安装 ${state.items.installed.length}`} color={state.items.installed.length > 0 ? 'success' : 'default'} variant="outlined" />
              <Chip size="small" label={`付费 ${state.items.marketplace.filter((item) => item.package.priceCents > 0).length}`} variant="outlined" />
            </Stack>
            {filteredMarketplace.length === 0 ? (
              <EmptyText>当前筛选条件下没有技能包。请调整搜索词、分类或安装状态。</EmptyText>
            ) : (
              <Grid container spacing={2}>
                {filteredMarketplace.map((item) => {
                  const packageUsageCount = skillUsageCount(state.items.usage, item.package.id);
                  const generationCount = skillUsageCount(state.items.usage, item.package.id, 'generation');
                  return (
                    <Grid key={item.package.id} size={{ xs: 12, md: 6, xl: 4 }}>
                      <Card variant="outlined" sx={{ height: '100%' }}>
                        <CardContent sx={{ height: '100%', minHeight: 292 }}>
                          <Stack spacing={1.5} sx={{ height: '100%' }}>
                            <Stack direction={{ xs: 'column', sm: 'row' }} justifyContent="space-between" spacing={1} alignItems={{ xs: 'flex-start', sm: 'center' }}>
                              <Typography variant="h3" sx={wrappingTextSx}>
                                {item.package.name}
                              </Typography>
                              <Chip size="small" label={skillInstallLabel(item)} color={item.installed ? 'success' : 'info'} />
                            </Stack>
                            <Typography color="text.secondary" sx={{ ...secondaryTextSx, minHeight: 48 }}>
                              {item.package.description || '-'}
                            </Typography>
                            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                              <Chip size="small" label={item.package.category || '未分类'} />
                              <Chip size="small" label={item.package.targetPlatform || '通用平台'} />
                              <Chip size="small" label={item.package.targetIndustry || '通用行业'} />
                              <Chip size="small" label={formatMoney(item.package.priceCents, item.package.currency)} />
                            </Stack>
                            <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                              格式：{item.package.supportedContentFormats.join('、') || '通用内容'} / 版本 {item.version?.version ?? '-'}
                            </Typography>
                            <Grid container spacing={1}>
                              <Grid size={6}>
                                <InfoRow label="总调用" value={String(packageUsageCount)} />
                              </Grid>
                              <Grid size={6}>
                                <InfoRow label="AI 创作" value={String(generationCount)} />
                              </Grid>
                            </Grid>
                            <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25, bgcolor: 'action.hover' }}>
                              <Typography variant="body2" fontWeight={700} sx={wrappingTextSx}>
                                使用入口
                              </Typography>
                              <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                                {item.installed
                                  ? '已进入工作区能力池，可在 AI 内容生成中选择，并服务战役内容任务的正文生成。'
                                  : '安装后会出现在 AI 创作技能选择中，供内容生成和战役任务后续使用。'}
                              </Typography>
                            </Box>
                            <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                              作者 {item.package.authorName || item.package.authorId || '-'}
                            </Typography>
                            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} sx={{ mt: 'auto' }}>
                              <Button variant="contained" disabled={item.installed || installingId === item.package.id} onClick={() => install(item, false)}>
                                {item.installed ? '已可使用' : '试用安装'}
                              </Button>
                              <Button variant="outlined" disabled={item.installed || installingId === item.package.id} onClick={() => install(item, true)}>
                                {item.package.priceCents > 0 ? '购买安装' : '免费安装'}
                              </Button>
                            </Stack>
                          </Stack>
                        </CardContent>
                      </Card>
                    </Grid>
                  );
                })}
              </Grid>
            )}
          </Stack>
        )}
      </Section>

      <Section title="已安装技能包">
        {state.items.installed.length === 0 ? (
          <EmptyText>暂无已安装技能包。安装后，技能包会进入 AI 生成弹窗和战役内容任务的可选创作能力。</EmptyText>
        ) : (
          <ProductTable minWidth={920}>
            <TableHead>
              <TableRow>
                <TableCell>技能包</TableCell>
                <TableCell>版本</TableCell>
                <TableCell>来源</TableCell>
                <TableCell>席位</TableCell>
                <TableCell>使用</TableCell>
                <TableCell>入口语义</TableCell>
                <TableCell>到期</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {state.items.installed.map((item) => {
                const packageId = item.entitlement.packageId;
                return (
                  <TableRow key={item.entitlement.id} hover>
                    <TableCell sx={{ minWidth: 180 }}>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {item.package?.name ?? packageId}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {item.package?.description || item.package?.category || '-'}
                      </Typography>
                    </TableCell>
                    <TableCell sx={{ minWidth: 140 }}>{item.version?.version ?? item.entitlement.versionId}</TableCell>
                    <TableCell>
                      <Chip size="small" label={item.entitlement.source} color={statusColor(item.entitlement.status)} />
                    </TableCell>
                    <TableCell>{item.entitlement.seats}</TableCell>
                    <TableCell sx={{ minWidth: 120 }}>
                      <Typography fontWeight={700}>{skillUsageCount(state.items.usage, packageId)}</Typography>
                      <Typography variant="body2" color="text.secondary">
                        创作 {skillUsageCount(state.items.usage, packageId, 'generation')}
                      </Typography>
                    </TableCell>
                    <TableCell sx={{ minWidth: 220 }}>
                      <Typography variant="body2" sx={wrappingTextSx}>
                        AI 生成可选；战役内容任务生成正文时可复用。
                      </Typography>
                    </TableCell>
                    <TableCell>{item.entitlement.expiresAt ? formatDate(item.entitlement.expiresAt) : '-'}</TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </ProductTable>
        )}
      </Section>
    </Stack>
  );
}

export function BrandComplianceView({ token, workspaceId, data }: ProductPageProps) {
  const [state, setState] = useState<
    AsyncState<{
      assets: BrandAsset[];
      guardrails: BrandGuardrail[];
      workflows: ApprovalWorkflow[];
      tasks: ApprovalTask[];
      checks: ComplianceCheck[];
      relations: AgencyClientRelation[];
      reports: ReportPackage[];
      recommendations: StrategyRecommendation[];
    }>
  >({
    ...emptyState,
    items: {
      assets: [],
      guardrails: [],
      workflows: [],
      tasks: [],
      checks: [],
      relations: [],
      reports: [],
      recommendations: [],
    },
  });
  const [assetForm, setAssetForm] = useState({ name: '', type: 'forbidden_phrase', content: '', channels: 'xiaohongshu', tags: 'compliance' });
  const [checkForm, setCheckForm] = useState({ title: '', content: '', channel: 'xiaohongshu' });
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(async () => {
    setState((current) => ({ ...current, loading: true, error: null }));
    try {
      const [assets, guardrails, workflows, tasks, checks, relations, reports, recommendations] = await Promise.all([
        fetchBrandAssets(token, workspaceId),
        fetchBrandGuardrails(token, workspaceId),
        fetchApprovalWorkflows(token, workspaceId),
        fetchApprovalTasks(token, workspaceId),
        fetchComplianceChecks(token, workspaceId),
        fetchAgencyClientRelations(token, workspaceId),
        fetchReportPackages(token, workspaceId),
        fetchStrategyRecommendations(token, workspaceId),
      ]);
      setState({
        items: { assets, guardrails, workflows, tasks, checks, relations, reports, recommendations },
        loading: false,
        error: null,
      });
    } catch (err) {
      setState((current) => ({ ...current, loading: false, error: errorMessage(err, '品牌合规数据加载失败') }));
    }
  }, [token, workspaceId]);

  useEffect(() => {
    void load();
  }, [load]);

  const createAssetAndGuardrail = async () => {
    if (!assetForm.name.trim()) {
      setState((current) => ({ ...current, error: '请填写品牌资产名称' }));
      return;
    }
    setSubmitting(true);
    try {
      const asset = await createBrandAsset(token, workspaceId, {
        name: assetForm.name.trim(),
        type: assetForm.type,
        content: assetForm.content.trim(),
        channels: commaValue(assetForm.channels),
        tags: commaValue(assetForm.tags),
        source: 'manual',
      });
      if (asset.content.trim()) {
        await createBrandGuardrail(token, workspaceId, {
          assetId: asset.id,
          name: `${asset.name} 守则`,
          category: 'claim_risk',
          channel: asset.channels[0] || 'xiaohongshu',
          severity: 'high',
          rules: [asset.content],
          action: '提交复核',
        });
      }
      setAssetForm({ name: '', type: 'forbidden_phrase', content: '', channels: 'xiaohongshu', tags: 'compliance' });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '品牌资产创建失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  const submitCheck = async () => {
    if (!checkForm.title.trim() && !checkForm.content.trim()) {
      setState((current) => ({ ...current, error: '请填写待检查内容' }));
      return;
    }
    setSubmitting(true);
    try {
      await submitComplianceCheck(token, workspaceId, {
        resourceType: 'content',
        channel: checkForm.channel,
        title: checkForm.title,
        content: checkForm.content,
      });
      setCheckForm({ title: '', content: '', channel: 'xiaohongshu' });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '合规检查提交失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  const createWorkflow = async () => {
    setSubmitting(true);
    try {
      await createApprovalWorkflow(token, workspaceId, {
        resourceType: 'content',
        resourceId: data.contents[0]?.id || 'manual_resource',
        name: '品牌法务双审',
        status: 'active',
        stages: [
          { name: '品牌审核', approverRole: 'brand_manager', requiredApprovals: 1 },
          { name: '法务审核', approverRole: 'legal', requiredApprovals: 1 },
        ],
      });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '审批流创建失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  const approveTask = async (task: ApprovalTask) => {
    setSubmitting(true);
    try {
      await processApprovalTask(token, workspaceId, task.id, { decision: 'approve', comment: '页面快速通过' });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '审批任务处理失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  const generateReport = async () => {
    setSubmitting(true);
    try {
      await generateReportPackage(token, workspaceId, {
        name: '经营与合规报告',
        reportType: 'monthly',
        audience: 'workspace_operator',
        periodStart: todayInputValue(),
        periodEnd: nextMonthInputValue(),
        sections: ['content_delivery', 'compliance_risks', 'media_matrix'],
      });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '报告生成失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  const createRelation = async () => {
    setSubmitting(true);
    try {
      await createAgencyClientRelation(token, workspaceId, {
        clientWorkspaceId: data.workspaces.find((workspace) => workspace.id !== workspaceId)?.id || workspaceId,
        clientName: '示例客户',
        status: 'active',
        scopes: ['content_review', 'reporting'],
        notes: '用于代理服务交付与月报归档',
      });
      await load();
    } catch (err) {
      setState((current) => ({ ...current, error: errorMessage(err, '客户关系创建失败') }));
    } finally {
      setSubmitting(false);
    }
  };

  const pendingTasks = state.items.tasks.filter((item) => item.status === 'pending');
  const highRiskChecks = state.items.checks.filter((item) => item.riskLevel === 'high');
  const mediumRiskChecks = state.items.checks.filter((item) => item.riskLevel === 'medium');
  const lowRiskChecks = state.items.checks.filter((item) => item.riskLevel === 'low' || item.riskLevel === 'none');
  const checkFindings = state.items.checks.flatMap((check) => check.findings);
  const highRiskFindings = checkFindings.filter((finding) => finding.severity === 'high');
  const enabledGuardrails = state.items.guardrails.filter((item) => item.enabled);
  const complianceActionSignals = complianceSignals(state.items);
  const guardrailCategories = Array.from(new Set(state.items.guardrails.map((item) => item.category).filter(Boolean)));
  const pendingRecommendations = state.items.recommendations.filter((item) => item.status !== 'done' && item.status !== 'applied');

  return (
    <Stack spacing={3}>
      <Grid container spacing={2}>
        <MetricCard label="品牌资产" value={state.items.assets.length} helper="表达、禁用词和素材规范" />
        <MetricCard label="守则" value={state.items.guardrails.length} helper="合规自动检查规则" />
        <MetricCard label="待审批" value={pendingTasks.length} helper="品牌/法务任务" />
        <MetricCard label="高风险检查" value={highRiskChecks.length} helper="需人工复核" tone={highRiskChecks.length > 0 ? 'error' : 'primary'} />
      </Grid>
      {state.error && <Alert severity="error">{state.error}</Alert>}

      <Section title="合规态势">
        <Stack spacing={2}>
          <Grid container spacing={1.5}>
            <Grid size={{ xs: 12, md: 4 }}>
              <SummaryTile
                label="检查项覆盖"
                value={`${state.items.checks.length} 次检查`}
                helper={`${enabledGuardrails.length} 条启用守则，覆盖 ${guardrailCategories.length} 类风险规则。`}
                chips={guardrailCategories.map((category) => ({ label: guardrailCategoryLabel(category), color: 'info' as const })).slice(0, 3)}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <SummaryTile
                label="风险分布"
                value={`${highRiskChecks.length}/${mediumRiskChecks.length}/${lowRiskChecks.length}`}
                helper="按高/中/低风险检查数量展示，优先处理高风险和有发现项的内容。"
                chips={[
                  { label: `高 ${highRiskChecks.length}`, color: highRiskChecks.length > 0 ? 'error' : 'default' },
                  { label: `中 ${mediumRiskChecks.length}`, color: mediumRiskChecks.length > 0 ? 'warning' : 'default' },
                  { label: `发现 ${checkFindings.length}`, color: checkFindings.length > 0 ? 'info' : 'default' },
                ]}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <SummaryTile
                label="待处理建议"
                value={complianceActionSignals[0]?.title ?? '暂无阻塞'}
                helper={complianceActionSignals[0]?.detail ?? '品牌资产、检查、审批和报告链路当前没有明显待办。'}
                chips={[
                  { label: `审批 ${pendingTasks.length}`, color: pendingTasks.length > 0 ? 'warning' : 'success' },
                  { label: `建议 ${pendingRecommendations.length}`, color: pendingRecommendations.length > 0 ? 'info' : 'default' },
                ]}
              />
            </Grid>
          </Grid>
          <SignalPanel signals={complianceActionSignals} emptyText="品牌资产、守则、检查、审批和报告链路已形成可用闭环。" />
        </Stack>
      </Section>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, lg: 4 }}>
          <Section title="品牌资产与守则">
            <Stack spacing={1.5}>
              <TextField size="small" label="名称" value={assetForm.name} onChange={(event) => setAssetForm((current) => ({ ...current, name: event.target.value }))} />
              <TextField size="small" label="类型" value={assetForm.type} onChange={(event) => setAssetForm((current) => ({ ...current, type: event.target.value }))} />
              <TextField size="small" label="内容/禁用表达" value={assetForm.content} onChange={(event) => setAssetForm((current) => ({ ...current, content: event.target.value }))} multiline minRows={2} />
              <TextField size="small" label="渠道" value={assetForm.channels} onChange={(event) => setAssetForm((current) => ({ ...current, channels: event.target.value }))} />
              <TextField size="small" label="标签" value={assetForm.tags} onChange={(event) => setAssetForm((current) => ({ ...current, tags: event.target.value }))} />
              <Button startIcon={<FactCheckOutlinedIcon />} variant="contained" onClick={createAssetAndGuardrail} disabled={submitting}>
                创建资产和守则
              </Button>
            </Stack>
          </Section>
        </Grid>
        <Grid size={{ xs: 12, lg: 8 }}>
          <Section
            title="品牌资产列表"
            action={
              <Button startIcon={<AutorenewIcon />} onClick={load} disabled={state.loading}>
                刷新
              </Button>
            }
          >
            {state.loading ? (
              <LoadingRow label="正在加载品牌合规数据" />
            ) : state.items.assets.length === 0 ? (
              <EmptyText>暂无品牌资产。请先录入禁用表达、授权边界、品牌语气或素材规范，再创建检查守则。</EmptyText>
            ) : (
              <ProductTable minWidth={900}>
                <TableHead>
                  <TableRow>
                    <TableCell>资产</TableCell>
                    <TableCell>渠道</TableCell>
                    <TableCell>标签</TableCell>
                    <TableCell>关联守则</TableCell>
                    <TableCell>状态</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {state.items.assets.map((asset) => {
                    const assetGuardrails = state.items.guardrails.filter((guardrail) => guardrail.assetId === asset.id);
                    return (
                      <TableRow key={asset.id} hover>
                        <TableCell sx={{ minWidth: 220 }}>
                          <Typography fontWeight={700} sx={wrappingTextSx}>
                            {asset.name}
                          </Typography>
                          <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                            {asset.content || asset.description || asset.type}
                          </Typography>
                        </TableCell>
                        <TableCell sx={{ minWidth: 140 }}>{asset.channels.join(', ') || '-'}</TableCell>
                        <TableCell sx={{ minWidth: 140 }}>{asset.tags.join(', ') || '-'}</TableCell>
                        <TableCell sx={{ minWidth: 190 }}>
                          <Stack spacing={0.75} alignItems="flex-start">
                            <Chip
                              size="small"
                              label={`${assetGuardrails.filter((guardrail) => guardrail.enabled).length}/${assetGuardrails.length} 启用`}
                              color={assetGuardrails.some((guardrail) => guardrail.enabled) ? 'success' : 'warning'}
                              variant="outlined"
                            />
                            <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                              {assetGuardrails.map((guardrail) => guardrailCategoryLabel(guardrail.category)).join('、') || '未配置守则'}
                            </Typography>
                          </Stack>
                        </TableCell>
                        <TableCell>
                          <Chip size="small" label={asset.status} color={statusColor(asset.status)} />
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </ProductTable>
            )}
            {state.items.guardrails.length > 0 && (
              <Stack spacing={1.25} sx={{ mt: 2 }}>
                <Divider />
                <Typography fontWeight={800}>检查守则摘要</Typography>
                <Grid container spacing={1}>
                  {state.items.guardrails.slice(0, 6).map((guardrail) => (
                    <Grid key={guardrail.id} size={{ xs: 12, md: 6 }}>
                      <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
                        <Stack spacing={0.75} sx={{ minWidth: 0 }}>
                          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                            <Chip size="small" label={guardrailCategoryLabel(guardrail.category)} color={riskColor(guardrail.severity)} />
                            <Chip size="small" label={guardrail.enabled ? '启用' : '停用'} color={guardrail.enabled ? 'success' : 'default'} variant="outlined" />
                          </Stack>
                          <Typography fontWeight={700} sx={wrappingTextSx}>
                            {guardrail.name}
                          </Typography>
                          <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                            {guardrail.rules[0] || guardrail.action || '-'}
                          </Typography>
                        </Stack>
                      </Box>
                    </Grid>
                  ))}
                </Grid>
              </Stack>
            )}
          </Section>
        </Grid>
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, lg: 4 }}>
          <Section title="合规检查">
            <Stack spacing={1.5}>
              <TextField size="small" label="标题" value={checkForm.title} onChange={(event) => setCheckForm((current) => ({ ...current, title: event.target.value }))} />
              <TextField size="small" label="渠道" value={checkForm.channel} onChange={(event) => setCheckForm((current) => ({ ...current, channel: event.target.value }))} />
              <TextField size="small" label="待检查内容" value={checkForm.content} onChange={(event) => setCheckForm((current) => ({ ...current, content: event.target.value }))} multiline minRows={4} />
              <Button startIcon={<CheckCircleOutlineIcon />} variant="contained" onClick={submitCheck} disabled={submitting}>
                提交检查
              </Button>
              <Button startIcon={<PlaylistAddCheckOutlinedIcon />} variant="outlined" onClick={createWorkflow} disabled={submitting}>
                创建审批流
              </Button>
            </Stack>
          </Section>
        </Grid>
        <Grid size={{ xs: 12, lg: 8 }}>
          <Section title="检查与审批">
            <Stack spacing={2}>
              {state.items.checks.length === 0 ? (
                <EmptyText>暂无合规检查。提交待发布内容后，系统会输出风险等级、发现项、证据和建议动作。</EmptyText>
              ) : (
                <ProductTable minWidth={920}>
                  <TableHead>
                    <TableRow>
                      <TableCell>检查</TableCell>
                      <TableCell>风险</TableCell>
                      <TableCell>发现与证据</TableCell>
                      <TableCell>建议动作</TableCell>
                      <TableCell>时间</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {state.items.checks.map((check) => {
                      const firstFinding = check.findings[0];
                      return (
                        <TableRow key={check.id} hover>
                          <TableCell sx={{ minWidth: 220 }}>
                            <Typography fontWeight={700} sx={wrappingTextSx}>
                              {check.summary || check.resourceType}
                            </Typography>
                            <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                              {check.channel} / {check.resourceType}
                            </Typography>
                          </TableCell>
                          <TableCell sx={{ minWidth: 120 }}>
                            <Stack spacing={0.75} alignItems="flex-start">
                              <Chip size="small" label={riskLabel(check.riskLevel)} color={riskColor(check.riskLevel)} />
                              <Chip size="small" label={check.status} color={statusColor(check.status)} variant="outlined" />
                            </Stack>
                          </TableCell>
                          <TableCell sx={{ minWidth: 260 }}>
                            <Typography fontWeight={700} sx={secondaryTextSx}>
                              {firstFinding?.finding || `${check.findings.length} 个发现项`}
                            </Typography>
                            <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                              {firstFinding ? `${guardrailCategoryLabel(firstFinding.category)} / ${firstFinding.evidence || '无证据摘录'}` : '暂无风险发现'}
                            </Typography>
                          </TableCell>
                          <TableCell sx={{ minWidth: 180 }}>
                            <Typography variant="body2" sx={wrappingTextSx}>
                              {firstFinding?.action || (check.riskLevel === 'high' ? '提交品牌/法务复核' : '按检查结果归档')}
                            </Typography>
                          </TableCell>
                          <TableCell>{formatDate(check.createdAt)}</TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </ProductTable>
              )}
              <Divider />
              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                <Chip size="small" label={`待审批 ${pendingTasks.length}`} color={pendingTasks.length > 0 ? 'warning' : 'success'} variant="outlined" />
                <Chip size="small" label={`高风险发现 ${highRiskFindings.length}`} color={highRiskFindings.length > 0 ? 'error' : 'default'} variant="outlined" />
                <Chip size="small" label={`审批流 ${state.items.workflows.length}`} variant="outlined" />
              </Stack>
              <Stack spacing={1}>
                {state.items.tasks.map((task) => (
                  <Stack
                    key={task.id}
                    direction={{ xs: 'column', md: 'row' }}
                    spacing={1}
                    alignItems={{ xs: 'stretch', md: 'center' }}
                    justifyContent="space-between"
                    sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25, minWidth: 0 }}
                  >
                    <Box sx={{ minWidth: 0 }}>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {task.stageName}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                        {task.resourceType}/{task.resourceId} / {task.assigneeRole || '未指定角色'}
                      </Typography>
                      {task.comment && (
                        <Typography variant="body2" color="text.secondary" sx={wrappingTextSx}>
                          {task.comment}
                        </Typography>
                      )}
                    </Box>
                    <Stack direction="row" spacing={1} alignItems="center" justifyContent={{ xs: 'space-between', md: 'flex-end' }}>
                      <Chip size="small" label={task.status} color={statusColor(task.status)} />
                      <Button size="small" disabled={task.status !== 'pending' || submitting} onClick={() => approveTask(task)}>
                        通过
                      </Button>
                    </Stack>
                  </Stack>
                ))}
                {state.items.tasks.length === 0 && <EmptyText>暂无审批任务</EmptyText>}
              </Stack>
            </Stack>
          </Section>
        </Grid>
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Section
            title="报告包"
            action={
              <Button startIcon={<AutoAwesomeOutlinedIcon />} variant="contained" onClick={generateReport} disabled={submitting}>
                生成报告
              </Button>
            }
          >
            {state.items.reports.length === 0 ? (
              <EmptyText>暂无报告。生成报告后会汇总内容交付、合规风险和媒体矩阵指标，便于经营复盘或客户交付。</EmptyText>
            ) : (
              <Stack spacing={1.25}>
                {state.items.reports.map((report) => (
                  <Card key={report.id} variant="outlined">
                    <CardContent>
                      <Stack spacing={1}>
                        <Stack direction={{ xs: 'column', sm: 'row' }} justifyContent="space-between" spacing={1} alignItems={{ xs: 'flex-start', sm: 'center' }}>
                          <Typography variant="h3" sx={wrappingTextSx}>
                            {report.name}
                          </Typography>
                          <Chip size="small" label={report.status} color={statusColor(report.status)} />
                        </Stack>
                        <Typography color="text.secondary" sx={secondaryTextSx}>
                          {report.summary || report.reportType}
                        </Typography>
                        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                          {report.sections.map((section) => (
                            <Chip key={section} size="small" label={section} variant="outlined" />
                          ))}
                          <Chip size="small" label={`${formatDate(report.periodStart)} - ${formatDate(report.periodEnd)}`} color="info" variant="outlined" />
                        </Stack>
                      </Stack>
                    </CardContent>
                  </Card>
                ))}
              </Stack>
            )}
          </Section>
        </Grid>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Section
            title="客户关系与策略建议"
            action={
              <Button startIcon={<AddIcon />} onClick={createRelation} disabled={submitting}>
                创建客户关系
              </Button>
            }
          >
            <Stack spacing={2}>
              <Stack spacing={1}>
                {state.items.relations.map((relation) => (
                  <Box key={relation.id} sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
                    <Stack spacing={0.75} sx={{ minWidth: 0 }}>
                      <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                        <Chip size="small" label={relation.status} color={statusColor(relation.status)} />
                        {relation.scopes.map((scope) => (
                          <Chip key={scope} size="small" label={scope} variant="outlined" />
                        ))}
                      </Stack>
                      <Typography fontWeight={700} sx={wrappingTextSx}>
                        {relation.clientName || relation.clientWorkspaceId}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                        {relation.notes || '用于客户经营报告、内容复核和交付归档。'}
                      </Typography>
                    </Stack>
                  </Box>
                ))}
                {state.items.relations.length === 0 && <EmptyText>暂无客户关系。创建后可把报告和复核交付绑定到代理服务对象。</EmptyText>}
              </Stack>
              <Divider />
              <Stack spacing={1.25}>
                {state.items.recommendations.map((item) => (
                  <Card key={item.id} variant="outlined">
                    <CardContent>
                      <Stack spacing={1}>
                        <Stack direction={{ xs: 'column', sm: 'row' }} justifyContent="space-between" spacing={1} alignItems={{ xs: 'flex-start', sm: 'center' }}>
                          <Typography variant="h3" sx={wrappingTextSx}>
                            {item.title}
                          </Typography>
                          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                            <Chip size="small" label={item.status} color={statusColor(item.status)} />
                            <Chip size="small" label={`置信 ${(item.confidence * 100).toFixed(0)}%`} variant="outlined" />
                          </Stack>
                        </Stack>
                        <Typography color="text.secondary" sx={secondaryTextSx}>
                          {item.rationale}
                        </Typography>
                        <Typography variant="body2" sx={wrappingTextSx}>
                          {item.action}
                        </Typography>
                        {item.evidence.length > 0 && (
                          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                            {item.evidence.slice(0, 3).map((evidence) => (
                              <Chip key={evidence} size="small" label={evidence} variant="outlined" />
                            ))}
                          </Stack>
                        )}
                      </Stack>
                    </CardContent>
                  </Card>
                ))}
                {state.items.recommendations.length === 0 && <EmptyText>暂无策略建议。生成报告或积累检查结果后，可沉淀优化动作。</EmptyText>}
              </Stack>
            </Stack>
          </Section>
        </Grid>
      </Grid>
    </Stack>
  );
}
