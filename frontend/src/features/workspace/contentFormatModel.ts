import type { Content, MediaPlatform } from '../../types';

export type PlatformContentFormatOption = {
  id: string;
  label: string;
  description: string;
  publishFormatId: string;
  capabilityFormat: string;
  publishingCapability: 'automatic' | 'manual';
};

export function platformContentFormatOptions(platform?: MediaPlatform): PlatformContentFormatOption[] {
  if (!platform) {
    return [];
  }
  const formats = platform.capabilities?.contentFormats?.length
    ? platform.capabilities.contentFormats
    : [platform.supportsArticle ? 'article' : '', platform.supportsImage ? 'image' : ''].filter(Boolean);
  const options: PlatformContentFormatOption[] = [];
  const add = (option: PlatformContentFormatOption) => {
    if (!options.some((item) => item.id === option.id)) {
      options.push(option);
    }
  };

  if (platform.type === 'xiaohongshu') {
    add({
      id: 'xhs_long_article',
      label: '长文',
      description: '适合观点、教程、产品种草和清单式正文。',
      publishFormatId: 'xiaohongshu_long_article',
      capabilityFormat: 'article',
      publishingCapability: 'automatic',
    });
    if (formats.includes('image')) {
      add({
        id: 'xhs_image_note',
        label: '图文笔记',
        description: '生成短标题、图文笔记文案和图片交接要求；当前浏览器只支持长文，图文笔记需补齐图片后人工发布。',
        publishFormatId: 'xiaohongshu_image_note',
        capabilityFormat: 'image',
        publishingCapability: 'manual',
      });
    }
    return options;
  }

  if (formats.includes('article')) {
    add({
      id: `${platform.type}_article`,
      label: '长文章',
      description: '适合图文平台正文、资讯稿和知识型内容。',
      publishFormatId: 'article',
      capabilityFormat: 'article',
      publishingCapability: supportsAutomaticPublishFormat(platform.type, 'article') ? 'automatic' : 'manual',
    });
  }
  if (formats.includes('image')) {
    add({
      id: `${platform.type}_image`,
      label: '图文稿',
      description: '生成适合配图发布的标题、正文和话题；图片补齐与发布由运营人员人工完成。',
      publishFormatId: 'image_note',
      capabilityFormat: 'image',
      publishingCapability: 'manual',
    });
  }
  if (options.length === 0) {
    add({
      id: `${platform.type}_article`,
      label: '通用长文章',
      description: '使用通用文章结构生成草稿。',
      publishFormatId: 'article',
      capabilityFormat: 'article',
      publishingCapability: supportsAutomaticPublishFormat(platform.type, 'article') ? 'automatic' : 'manual',
    });
  }
  return options;
}

export function contentPublishFormatId(content: Content | undefined, platformType: string) {
  const attributed = content?.attributionMetadata?.publishFormatId;
  if (typeof attributed === 'string' && attributed.trim()) {
    return attributed.trim();
  }
  return platformType === 'xiaohongshu' ? 'xiaohongshu_long_article' : 'article';
}

export function supportsAutomaticPublishFormat(platformType: string, publishFormatId: string) {
  if (platformType === 'xiaohongshu') {
    return publishFormatId === 'xiaohongshu_long_article';
  }
  return publishFormatId === 'article' && ['netease', 'toutiao', 'sohu'].includes(platformType);
}

export function platformPublishFormatOption(platform: MediaPlatform | undefined, publishFormatId: string) {
  return platformContentFormatOptions(platform).find((option) => option.publishFormatId === publishFormatId);
}
