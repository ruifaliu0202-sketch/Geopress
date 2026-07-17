import type { MediaAccountMatrixItem, MediaPlatform, WorkspaceData } from '../../../types';

export const matrixOverviewKey = '__overview__';

export type MatrixPlatformKey = string;

export type MatrixPlatformConfig = {
  key: MatrixPlatformKey;
  type: string;
  label: string;
  iconLabel: string;
  description: string;
};

const platformDescriptions: Record<string, string> = {
  sohu: '承接手机号登录、发布任务和数据回流。',
  xiaohongshu: '纳管账号资源、账号状态和可见数据快照。',
  toutiao: '维护账号资产、发布任务和单篇内容阅读互动数据。',
  netease: '维护账号资产、发布任务和单篇内容阅读互动数据。',
};

function platformDescription(platform: MediaPlatform) {
  return platformDescriptions[platform.type] ?? '维护该平台的账号资产、授权状态、发布任务和指标回流。';
}

function platformIconLabel(platform: MediaPlatform) {
  const label = platform.name.trim() || platform.type.trim() || '媒';
  return Array.from(label)[0] ?? '媒';
}

function fallbackPlatform(platformId: string, label?: string): MediaPlatform {
  return {
    id: platformId,
    name: label?.trim() || platformId || '未知平台',
    type: '',
    enabled: false,
    supportsArticle: false,
    supportsImage: false,
    supportsScheduling: false,
    credentialFields: [],
  };
}

function matrixItemPlatform(item: MediaAccountMatrixItem, data: WorkspaceData) {
  const platformId = item.account.platformId || item.platform.id;
  return (
    data.mediaPlatforms.find((platform) => platform.id === platformId) ??
    (item.platform.id === platformId ? item.platform : fallbackPlatform(platformId, item.platform.name))
  );
}

export function buildMatrixPlatformConfigs(data: WorkspaceData, items: MediaAccountMatrixItem[]) {
  const platforms = new Map<string, MediaPlatform>();

  data.mediaPlatforms
    .filter((platform) => platform.enabled)
    .forEach((platform) => platforms.set(platform.id, platform));

  items.forEach((item) => {
    const platform = matrixItemPlatform(item, data);
    const platformId = platform.id || item.account.platformId;
    if (platformId && !platforms.has(platformId)) {
      platforms.set(platformId, platform.id ? platform : fallbackPlatform(platformId, platform.name));
    }
  });

  return Array.from(platforms.values()).map<MatrixPlatformConfig>((platform) => ({
    key: platform.id,
    type: platform.type,
    label: platform.name || platform.id,
    iconLabel: platformIconLabel(platform),
    description: platformDescription(platform),
  }));
}

export function platformConfigByKey(configs: MatrixPlatformConfig[], platformKey: MatrixPlatformKey) {
  return configs.find((platform) => platform.key === platformKey);
}

export function platformKeyForId(platformId: string) {
  return platformId;
}
