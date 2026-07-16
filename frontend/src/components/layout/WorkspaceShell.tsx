import { useState } from 'react';
import type { ReactNode } from 'react';
import {
  AppBar,
  Box,
  Button,
  Divider,
  Drawer,
  IconButton,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Stack,
  Toolbar,
  Tooltip,
  Typography,
} from '@mui/material';
import { alpha } from '@mui/material/styles';
import ChevronLeftIcon from '@mui/icons-material/ChevronLeft';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import MenuIcon from '@mui/icons-material/Menu';
import type { NavItem, ViewKey } from '../../appTypes';

const expandedNavWidth = 216;
const collapsedNavWidth = 64;
const topBarHeight = 64;
const moduleOrder: Record<string, number> = {
  home: 10,
  create: 20,
  publish: 30,
  library: 40,
  matrix: 50,
  settings: 60,
};

type NavGroup = {
  key: string;
  label?: string;
  items: NavItem[];
};

function groupNavigationItems(items: NavItem[]): NavGroup[] {
  const sortedItems = items
    .map((item, index) => ({ item, index }))
    .sort((left, right) => {
      const leftModule = left.item.module ? moduleOrder[left.item.module] ?? 999 : 999;
      const rightModule = right.item.module ? moduleOrder[right.item.module] ?? 999 : 999;
      if (leftModule !== rightModule) {
        return leftModule - rightModule;
      }
      const leftOrder = left.item.order ?? left.index;
      const rightOrder = right.item.order ?? right.index;
      return leftOrder - rightOrder;
    })
    .map(({ item }) => item);

  return sortedItems.reduce<NavGroup[]>((groups, item, index) => {
    const label = item.moduleLabel ?? item.group;
    const key = item.module ?? item.group ?? `ungrouped-${index}`;
    const previousGroup = groups[groups.length - 1];
    if (previousGroup && previousGroup.label === label) {
      previousGroup.items.push(item);
      return groups;
    }

    groups.push({
      key,
      label,
      items: [item],
    });
    return groups;
  }, []);
}

function BrandMark({ collapsed }: { collapsed?: boolean }) {
  return (
    <Stack
      direction="row"
      alignItems="center"
      spacing={1.25}
      sx={{
        minWidth: 0,
        justifyContent: collapsed ? 'center' : 'flex-start',
        width: '100%',
      }}
    >
      <Box
        sx={{
          display: 'grid',
          placeItems: 'center',
          width: 34,
          height: 34,
          flex: '0 0 auto',
          borderRadius: 1,
          bgcolor: 'primary.main',
          color: 'primary.contrastText',
          fontWeight: 800,
        }}
      >
        G
      </Box>
      {!collapsed && (
        <Box sx={{ minWidth: 0 }}>
          <Typography variant="h3" sx={{ lineHeight: 1.1 }}>
            Geopress
          </Typography>
          <Typography variant="caption" color="text.secondary" noWrap>
            内容发布工作台
          </Typography>
        </Box>
      )}
    </Stack>
  );
}

function NavigationList({
  activeView,
  items,
  collapsed,
  mobile,
  onNavigate,
}: {
  activeView: ViewKey;
  items: NavItem[];
  collapsed: boolean;
  mobile?: boolean;
  onNavigate: (view: ViewKey) => void;
}) {
  const groups = groupNavigationItems(items);

  return (
    <List disablePadding sx={{ display: 'grid', gap: collapsed ? 0.5 : 1, minWidth: 0 }}>
      {groups.map((group, groupIndex) => (
        <Box key={group.key} component="li" sx={{ display: 'grid', gap: 0.35, minWidth: 0, listStyle: 'none' }}>
          {group.label && !collapsed && (
            <Typography
              variant="overline"
              color="text.secondary"
              sx={{
                display: 'block',
                px: 1.5,
                lineHeight: 1.6,
                fontWeight: 800,
                fontSize: 11,
                overflow: 'hidden',
                textOverflow: 'ellipsis',
                whiteSpace: 'nowrap',
              }}
            >
              {group.label}
            </Typography>
          )}
          {collapsed && groupIndex > 0 && <Divider flexItem sx={{ mx: 1, my: 0.25 }} />}
          {group.items.map((item) => {
            const selected = activeView === item.key;
            const button = (
              <ListItemButton
                key={item.key}
                selected={selected}
                onClick={() => onNavigate(item.key)}
                data-tour-id={`${mobile ? 'mobile-nav' : 'nav'}-${item.key}`}
                sx={{
                  minHeight: 38,
                  justifyContent: collapsed ? 'center' : 'flex-start',
                  px: collapsed ? 1.25 : 1.5,
                  borderRadius: 1,
                  minWidth: 0,
                  position: 'relative',
                  overflow: 'hidden',
                  color: selected ? 'text.primary' : 'text.secondary',
                  '&::before': {
                    content: '""',
                    position: 'absolute',
                    left: 0,
                    top: 7,
                    bottom: 7,
                    width: 3,
                    borderRadius: '0 999px 999px 0',
                    bgcolor: selected ? 'primary.main' : 'transparent',
                  },
                  '&:hover': {
                    bgcolor: 'action.hover',
                    color: 'text.primary',
                  },
                  '&.Mui-selected': {
                    bgcolor: 'action.selected',
                    color: 'text.primary',
                    '&:hover': {
                      bgcolor: (theme) => alpha(theme.palette.primary.main, 0.14),
                    },
                    '& .MuiListItemIcon-root': {
                      color: 'primary.main',
                    },
                  },
                }}
              >
                <ListItemIcon
                  sx={{
                    minWidth: collapsed ? 0 : 36,
                    color: selected ? 'primary.main' : 'text.secondary',
                    justifyContent: 'center',
                    flex: '0 0 auto',
                  }}
                >
                  {item.icon}
                </ListItemIcon>
                {!collapsed && (
                  <ListItemText
                    primary={item.label}
                    primaryTypographyProps={{ fontWeight: 700, noWrap: true, fontSize: 13 }}
                    sx={{ minWidth: 0 }}
                  />
                )}
              </ListItemButton>
            );

            if (!collapsed) {
              return button;
            }

            return (
              <Tooltip key={item.key} title={item.label} placement="right">
                {button}
              </Tooltip>
            );
          })}
        </Box>
      ))}
    </List>
  );
}

function DesktopSideNav({
  activeView,
  items,
  collapsed,
  onNavigate,
  onToggle,
}: {
  activeView: ViewKey;
  items: NavItem[];
  collapsed: boolean;
  onNavigate: (view: ViewKey) => void;
  onToggle: () => void;
}) {
  return (
    <Box
      component="aside"
      sx={{
        display: { xs: 'none', lg: 'flex' },
        position: 'sticky',
        top: 0,
        height: '100vh',
        width: collapsed ? collapsedNavWidth : expandedNavWidth,
        flex: `0 0 ${collapsed ? collapsedNavWidth : expandedNavWidth}px`,
        flexDirection: 'column',
        borderRight: '1px solid',
        borderColor: 'divider',
        bgcolor: 'background.paper',
        boxShadow: '1px 0 0 rgba(15, 23, 42, 0.02)',
        transition: (theme) =>
          theme.transitions.create(['width', 'flex-basis'], {
            duration: theme.transitions.duration.shorter,
          }),
      }}
    >
      <Stack spacing={1.25} sx={{ p: 1.5, minHeight: 0, flex: 1 }}>
        <Stack
          direction="row"
          alignItems="center"
          justifyContent={collapsed ? 'center' : 'space-between'}
          spacing={1}
          sx={{ minHeight: 42 }}
        >
          <BrandMark collapsed={collapsed} />
          {!collapsed && (
            <Tooltip title="折叠菜单">
              <IconButton size="small" onClick={onToggle} aria-label="折叠菜单">
                <ChevronLeftIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
        </Stack>
        {collapsed && (
          <Tooltip title="展开菜单" placement="right">
            <IconButton size="small" onClick={onToggle} aria-label="展开菜单" sx={{ alignSelf: 'center' }}>
              <ChevronRightIcon fontSize="small" />
            </IconButton>
          </Tooltip>
        )}
        <Divider sx={{ borderColor: 'divider' }} />
        <Box sx={{ overflowY: 'auto', pr: collapsed ? 0 : 0.5 }}>
          <NavigationList activeView={activeView} items={items} collapsed={collapsed} onNavigate={onNavigate} />
        </Box>
      </Stack>
    </Box>
  );
}

function MobileTopNav({
  activeView,
  items,
  onNavigate,
}: {
  activeView: ViewKey;
  items: NavItem[];
  onNavigate: (view: ViewKey) => void;
}) {
  const [open, setOpen] = useState(false);
  const navigate = (view: ViewKey) => {
    onNavigate(view);
    setOpen(false);
  };

  return (
    <>
      <Button
        startIcon={<MenuIcon />}
        variant="outlined"
        onClick={() => setOpen(true)}
        data-tour-id="mobile-nav-menu"
        sx={{ display: { xs: 'inline-flex', lg: 'none' }, flex: '0 0 auto' }}
      >
        菜单
      </Button>
      <Drawer
        open={open}
        onClose={() => setOpen(false)}
        ModalProps={{ keepMounted: true }}
        PaperProps={{
          sx: {
            width: 288,
            maxWidth: 'calc(100vw - 32px)',
            p: 2,
          },
        }}
      >
        <Stack spacing={2} sx={{ minHeight: '100%' }}>
          <BrandMark />
          <Divider />
          <NavigationList activeView={activeView} items={items} collapsed={false} mobile onNavigate={navigate} />
        </Stack>
      </Drawer>
    </>
  );
}

export function WorkspaceShell({
  activeView,
  navItems,
  topShortcuts,
  rightContext,
  children,
  onNavigate,
}: {
  activeView: ViewKey;
  navItems: NavItem[];
  topShortcuts: ReactNode;
  rightContext?: ReactNode;
  children: ReactNode;
  onNavigate: (view: ViewKey) => void;
}) {
  const [navCollapsed, setNavCollapsed] = useState(false);
  const activeItem = navItems.find((item) => item.key === activeView);
  const activeModuleLabel = activeItem?.moduleLabel ?? activeItem?.group ?? 'Workspace';

  return (
    <Box sx={{ minHeight: '100vh', bgcolor: 'background.default', display: 'flex' }}>
      <DesktopSideNav
        activeView={activeView}
        items={navItems}
        collapsed={navCollapsed}
        onNavigate={onNavigate}
        onToggle={() => setNavCollapsed((value) => !value)}
      />

      <Box sx={{ flex: 1, minWidth: 0, display: 'flex', flexDirection: 'column' }}>
        <AppBar
          position="sticky"
          color="inherit"
          elevation={0}
          sx={{
            top: 0,
            borderBottom: '1px solid',
            borderColor: 'divider',
            bgcolor: (theme) => alpha(theme.palette.background.paper, 0.96),
            backdropFilter: 'blur(8px)',
            zIndex: (theme) => theme.zIndex.appBar,
          }}
        >
          <Toolbar
            sx={{
              minHeight: topBarHeight,
              gap: 1.5,
              justifyContent: 'space-between',
              alignItems: 'center',
              px: { xs: 2, md: 3 },
            }}
          >
            <Stack direction="row" alignItems="center" spacing={1.25} sx={{ minWidth: 0, flex: { xs: 1, lg: '0 0 auto' } }}>
              <MobileTopNav activeView={activeView} items={navItems} onNavigate={onNavigate} />
              <Box sx={{ display: { xs: 'none', lg: 'block' } }}>
                <Typography variant="caption" color="text.secondary" sx={{ display: 'block', fontWeight: 800 }}>
                  {activeModuleLabel}
                </Typography>
                <Typography variant="h3" noWrap>
                  {activeItem?.label ?? '工作区'}
                </Typography>
              </Box>
            </Stack>
            <Box
              sx={{
                minWidth: 0,
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'flex-end',
                gap: 1,
                flexWrap: 'wrap',
                '& .MuiIconButton-root': {
                  borderRadius: 1,
                },
              }}
            >
              {topShortcuts}
            </Box>
          </Toolbar>
        </AppBar>

        <Box
          sx={{
            flex: 1,
            minHeight: 0,
            p: { xs: 2, md: 2.5 },
          }}
        >
          <Box
            sx={{
              display: 'grid',
              gridTemplateColumns: {
                xs: 'minmax(0, 1fr)',
                lg: rightContext ? 'minmax(0, 1fr) minmax(264px, 288px)' : 'minmax(0, 1fr)',
                xl: rightContext ? 'minmax(0, 1fr) minmax(272px, 304px)' : 'minmax(0, 1fr)',
              },
              gap: { xs: 2, lg: 2.5 },
              alignItems: 'start',
              maxWidth: 1680,
              mx: 'auto',
            }}
          >
            <Box component="main" sx={{ minWidth: 0 }}>
              {children}
            </Box>
            {rightContext && (
              <Box
                component="aside"
                sx={{
                  minWidth: 0,
                  display: 'block',
                }}
              >
                {rightContext}
              </Box>
            )}
          </Box>
        </Box>
      </Box>
    </Box>
  );
}
