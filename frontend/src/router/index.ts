/**
 * Vue Router configuration for Sub2API frontend
 * Defines all application routes with lazy loading and navigation guards
 */

import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { usePelicanMetadataStore } from '@/stores/pelicanMetadata'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import { useNavigationLoadingState } from '@/composables/useNavigationLoading'
import { useRoutePrefetch } from '@/composables/useRoutePrefetch'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { getSetupStatus } from '@/api/setup'
import { resolveCompletedSetupRedirectPath } from './setupRedirect'
import { resolveDocumentTitle } from './title'
import { hasLeaderboardAccountAge } from '@/utils/leaderboardAccess'
import { modelApiPath } from '@/views/public/modelApiCatalog'

if (typeof window !== 'undefined' && 'scrollRestoration' in window.history) {
  window.history.scrollRestoration = 'manual'
}

/**
 * Route definitions with lazy loading
 */
const routes: RouteRecordRaw[] = [
  // ==================== Setup Routes ====================
  {
    path: '/setup',
    name: 'Setup',
    component: () => import('@/views/setup/SetupWizardView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Setup'
    }
  },

  {
    path: '/desktop/authorize',
    name: 'DesktopAuthorize',
    component: () => import('@/views/auth/DesktopAuthorizeView.vue'),
    meta: { requiresAuth: true, title: '桌面端授权' }
  },

  // ==================== Public Routes ====================
  {
    path: '/home',
    name: 'Home',
    component: () => import('@/views/HomeView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Home'
    }
  },
  {
    path: '/tutorial',
    name: 'Tutorial',
    component: () => import('@/views/public/TutorialView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Tutorial'
    }
  },
  {
    path: '/api-reference',
    redirect: { name: 'SeedanceApiReference' }
  },
  {
    path: `${modelApiPath}/:docKey?`,
    name: 'ModelApiReference',
    component: () => import('@/views/public/SeedanceApiReference.vue'),
    meta: { requiresAuth: false, title: '模型 API 参考' }
  },
  {
    path: '/tutorial/seedance-video/api/:operationId?',
    alias: '/tutorial/seedance-video/api-reference/:operationId?',
    name: 'SeedanceApiReference',
    component: () => import('@/views/public/SeedanceApiReference.vue'),
    meta: { requiresAuth: false, title: 'Seedance API 参考' }
  },
  {
    path: '/tutorial/:slug',
    name: 'TutorialPage',
    component: () => import('@/views/public/TutorialView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Tutorial'
    }
  },
  {
    path: '/models',
    name: 'ModelPlaza',
    component: () => import('@/views/public/ModelPlazaView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Model Plaza'
    }
  },
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/HomeView.vue'),
    props: { authMode: 'login' },
    meta: {
      requiresAuth: false,
      title: 'Login',
      titleKey: 'auth.signIn'
    }
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/views/HomeView.vue'),
    props: { authMode: 'register' },
    meta: {
      requiresAuth: false,
      title: 'Register',
      titleKey: 'auth.createAccount'
    }
  },
  {
    path: '/email-verify',
    name: 'EmailVerify',
    component: () => import('@/views/auth/EmailVerifyView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Verify Email'
    }
  },
  {
    path: '/auth/callback',
    name: 'OAuthCallback',
    alias: '/auth/oauth/callback',
    component: () => import('@/views/auth/OAuthCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'OAuth Callback',
      titleKey: 'auth.oauthCallbackPageTitle'
    }
  },
  {
    path: '/auth/linuxdo/callback',
    name: 'LinuxDoOAuthCallback',
    component: () => import('@/views/auth/LinuxDoCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'LinuxDo OAuth Callback',
      titleKey: 'auth.linuxdoCallbackPageTitle'
    }
  },
  {
    path: '/auth/wechat/callback',
    name: 'WeChatOAuthCallback',
    component: () => import('@/views/auth/WechatCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'WeChat OAuth Callback',
      titleKey: 'auth.wechatCallbackPageTitle'
    }
  },
  {
    path: '/auth/wechat/payment/callback',
    name: 'WeChatPaymentOAuthCallback',
    component: () => import('@/views/auth/WechatPaymentCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'WeChat Payment Callback',
      titleKey: 'auth.wechatPaymentCallbackPageTitle'
    }
  },
  {
    path: '/auth/oidc/callback',
    name: 'OIDCOAuthCallback',
    component: () => import('@/views/auth/OidcCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'OIDC OAuth Callback',
      titleKey: 'auth.oidcCallbackPageTitle'
    }
  },
  {
    path: '/forgot-password',
    name: 'ForgotPassword',
    component: () => import('@/views/auth/ForgotPasswordView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Forgot Password',
      titleKey: 'auth.forgotPasswordTitle'
    }
  },
  {
    path: '/reset-password',
    name: 'ResetPassword',
    component: () => import('@/views/auth/ResetPasswordView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Reset Password'
    }
  },
  {
    path: '/key-usage',
    name: 'KeyUsage',
    component: () => import('@/views/KeyUsageView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Key Usage',
    }
  },
  {
    path: '/legal/:documentId',
    name: 'LegalDocument',
    component: () => import('@/views/public/LegalDocumentView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Legal Document'
    }
  },

  // ==================== User Routes ====================
  {
    path: '/',
    redirect: '/home'
  },
  {
    path: '/dashboard',
    name: 'Dashboard',
    component: () => import('@/views/user/DashboardView.vue'),
    props: route => ({ openChannelStatus: route.query.section === 'monitor' }),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Dashboard',
      titleKey: 'dashboard.title',
      descriptionKey: 'dashboard.welcomeMessage'
    }
  },
  {
    path: '/keys',
    name: 'Keys',
    component: () => import('@/views/user/KeysView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'API Keys',
      titleKey: 'keys.title',
      descriptionKey: 'keys.description'
    }
  },
  {
    path: '/my-accounts',
    name: 'MyAccounts',
    component: () => import('@/views/user/MyAccountsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'My Accounts',
      titleKey: 'myAccounts.title',
      descriptionKey: 'myAccounts.description',
      requiresAccountShare: true
    }
  },
  {
    path: '/pelican-tests',
    name: 'PelicanTests',
    component: () => import('@/views/user/PelicanTestsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: '鹈鹕测试'
    }
  },
  {
    path: '/usage',
    name: 'Usage',
    component: () => import('@/views/user/UsageView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Usage & Subscriptions',
      titleKey: 'usage.combinedTitle',
      descriptionKey: 'usage.combinedDescription'
    }
  },
  {
    path: '/annual-report',
    name: 'AnnualReport',
    component: () => import('@/views/user/AnnualReportView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: '2026 Annual Report',
      titleKey: 'usage.annualReport.title',
      descriptionKey: 'usage.annualReport.description'
    }
  },
  {
    path: '/leaderboard',
    name: 'Leaderboard',
    component: () => import('@/views/user/LeaderboardView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      requiresLeaderboardAge: true,
      title: 'Leaderboard',
      titleKey: 'leaderboard.title',
      descriptionKey: 'leaderboard.description'
    }
  },
  {
    path: '/welfare',
    name: 'Welfare',
    component: () => import('@/views/user/WelfareView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Welfare',
      titleKey: 'welfare.title',
      descriptionKey: 'welfare.subtitle',
      requiresWelfare: true
    }
  },
  {
    path: '/chat-images',
    alias: '/studio-bridge/launch',
    name: 'ChatImageStudio',
    component: () => import('@/views/user/LuoyeAILaunchView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Chat & Images',
      titleKey: 'chatImageStudio.title',
      descriptionKey: 'chatImageStudio.subtitle',
      hideHeaderTitle: true,
      denseWorkspace: true
    }
  },
  {
    path: '/studio-bridge/session-probe',
    name: 'StudioBridgeSessionProbe',
    component: () => import('@/views/user/StudioBridgeSessionProbeView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Studio Bridge Session Probe',
      hideHeaderTitle: true,
      denseWorkspace: true
    }
  },
  {
    path: '/image-manager',
    name: 'ImageManager',
    component: () => import('@/views/user/ImageManagerView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Image Manager',
      titleKey: 'imageManager.title',
      descriptionKey: 'imageManager.subtitle'
    }
  },
  {
    path: '/chat-images/native',
    name: 'ChatImageStudioNative',
    component: () => import('@/views/user/ChatImageStudioView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Chat & Images',
      titleKey: 'chatImageStudio.title',
      descriptionKey: 'chatImageStudio.subtitle'
    }
  },
  {
    path: '/chat',
    name: 'ChatStudio',
    component: () => import('@/views/user/ChatStudioView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'AI Chat',
      titleKey: 'chatStudio.title',
      descriptionKey: 'chatStudio.subtitle'
    }
  },
  {
    path: '/image-creator',
    name: 'ImageCreator',
    component: () => import('@/views/user/ImageCreatorView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Image Creator',
      titleKey: 'imageCreator.title',
      descriptionKey: 'imageCreator.subtitle'
    }
  },
  {
    path: '/tickets',
    name: 'Tickets',
    component: () => import('@/views/user/TicketsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Tickets',
      titleKey: 'tickets.title',
      descriptionKey: 'tickets.description'
    }
  },
  {
    path: '/affiliate',
    name: 'Affiliate',
    component: () => import('@/views/user/AffiliateView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Affiliate',
      titleKey: 'affiliate.title',
      descriptionKey: 'affiliate.description'
    }
  },
  {
    path: '/available-channels',
    name: 'UserAvailableChannels',
    component: () => import('@/views/user/AvailableChannelsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Available Channels',
      titleKey: 'availableChannels.title',
      descriptionKey: 'availableChannels.description'
    }
  },
  {
    path: '/profile',
    name: 'Profile',
    component: () => import('@/views/user/ProfileView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Profile',
      titleKey: 'profile.title',
      descriptionKey: 'profile.description'
    }
  },
  {
    path: '/subscriptions',
    name: 'Subscriptions',
    component: () => import('@/views/user/SubscriptionsView.vue'),
    beforeEnter: () => ({ path: '/usage', hash: '#subscriptions' }),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'My Subscriptions',
      titleKey: 'userSubscriptions.title',
      descriptionKey: 'userSubscriptions.description'
    }
  },
  {
    path: '/purchase',
    name: 'PurchaseSubscription',
    component: () => import('@/views/user/PaymentView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Purchase Subscription',
      titleKey: 'nav.buySubscription',
      descriptionKey: 'purchase.description',
      requiresPayment: true
    }
  },
  {
    path: '/group-buy',
    name: 'GroupBuy',
    component: () => import('@/views/user/GroupBuyView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Group Buy',
      titleKey: 'nav.groupBuy',
      requiresPayment: true,
      requiresGroupBuy: true
    }
  },
  {
    path: '/orders',
    name: 'OrderList',
    component: () => import('@/views/user/UserOrdersView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'My Orders',
      titleKey: 'nav.myOrders',
      requiresPayment: true
    }
  },
  {
    path: '/payment/qrcode',
    name: 'PaymentQRCode',
    component: () => import('@/views/user/PaymentQRCodeView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Payment',
      titleKey: 'payment.qr.scanToPay',
      requiresPayment: true
    }
  },
  {
    path: '/payment/result',
    name: 'PaymentResult',
    component: () => import('@/views/user/PaymentResultView.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Payment Result',
      titleKey: 'payment.result.title',
      requiresPayment: false
    }
  },
  {
    path: '/payment/stripe',
    name: 'StripePayment',
    component: () => import('@/views/user/StripePaymentView.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Stripe Payment',
      titleKey: 'payment.stripePay',
      requiresPayment: false
    }
  },
  {
    path: '/payment/airwallex',
    name: 'AirwallexPayment',
    component: () => import('@/views/user/AirwallexPaymentView.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Airwallex Payment',
      titleKey: 'payment.airwallexPay',
      requiresPayment: false
    }
  },
  {
    path: '/payment/stripe-popup',
    name: 'StripePopup',
    component: () => import('@/views/user/StripePopupView.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Payment',
      requiresPayment: false
    }
  },
  {
    path: '/custom/:id',
    name: 'CustomPage',
    component: () => import('@/views/user/CustomPageView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Custom Page',
      titleKey: 'customPage.title',
    }
  },

  // ==================== Admin Routes ====================
  {
    path: '/admin',
    redirect: '/admin/dashboard'
  },
  {
    path: '/admin/dashboard',
    name: 'AdminDashboard',
    component: () => import('@/views/admin/DashboardView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Admin Dashboard',
      titleKey: 'admin.dashboard.title',
      descriptionKey: 'admin.dashboard.description'
    }
  },
  {
    path: '/admin/ops',
    name: 'AdminOps',
    component: () => import('@/views/admin/ops/OpsDashboard.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Ops Monitoring',
      titleKey: 'admin.ops.title',
      descriptionKey: 'admin.ops.description'
    }
  },
  {
    path: '/admin/users',
    name: 'AdminUsers',
    component: () => import('@/views/admin/UsersView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'User Management',
      titleKey: 'admin.users.title',
      descriptionKey: 'admin.users.description'
    }
  },
  {
    path: '/admin/groups',
    name: 'AdminGroups',
    component: () => import('@/views/admin/GroupsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Group Management',
      titleKey: 'admin.groups.title',
      descriptionKey: 'admin.groups.description'
    }
  },
  {
    path: '/admin/channels',
    redirect: '/admin/channels/pricing'
  },
  {
    path: '/admin/channels/pricing',
    name: 'AdminChannels',
    component: () => import('@/views/admin/ChannelsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Channel Management',
      titleKey: 'admin.channels.title',
      descriptionKey: 'admin.channels.description'
    }
  },
  {
    path: '/admin/globalaiopc-v2',
    name: 'AdminGlobalAIOPCVideo',
    component: () => import('@/views/admin/GlobalAIOPCVideoView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: 'GlobalAIOPC V2 视频' }
  },
  {
    path: '/admin/channels/monitor',
    name: 'AdminChannelMonitor',
    component: () => import('@/views/admin/ChannelMonitorView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Channel Monitor',
      titleKey: 'admin.channelMonitor.title',
      descriptionKey: 'admin.channelMonitor.description'
    }
  },
  {
    path: '/monitor',
    name: 'ChannelStatus',
    redirect: to => ({ name: 'Dashboard', query: { ...to.query, section: 'monitor' } })
  },
  {
    path: '/admin/subscriptions',
    name: 'AdminSubscriptions',
    component: () => import('@/views/admin/SubscriptionsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Subscription Management',
      titleKey: 'admin.subscriptions.title',
      descriptionKey: 'admin.subscriptions.description'
    }
  },
  {
    path: '/admin/pixel-cafe/rooms',
    name: 'AdminPixelCafeRooms',
    component: () => import('@/views/admin/pixelCafe/AdminCafeRoomsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      requiresPixelCafe: true,
      title: 'Pixel Cafe Rooms',
      titleKey: 'admin.pixelCafe.title',
      descriptionKey: 'admin.pixelCafe.description',
      denseWorkspace: true,
    },
  },
  {
    path: '/admin/accounts',
    name: 'AdminAccounts',
    component: () => import('@/views/admin/AccountsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Account Management',
      titleKey: 'admin.accounts.title',
      descriptionKey: 'admin.accounts.description'
    }
  },
  {
    path: '/admin/shared-accounts',
    name: 'AdminSharedAccounts',
    component: () => import('@/views/admin/AccountsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Shared Account Management',
      titleKey: 'admin.sharedAccounts.title',
      descriptionKey: 'admin.sharedAccounts.description',
      requiresAccountShare: true
    }
  },
  {
    path: '/admin/announcements',
    name: 'AdminAnnouncements',
    component: () => import('@/views/admin/AnnouncementsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Announcements',
      titleKey: 'admin.announcements.title',
      descriptionKey: 'admin.announcements.description'
    }
  },
  {
    path: '/admin/tutorials',
    name: 'AdminTutorialPages',
    component: () => import('@/views/admin/TutorialPagesView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Tutorial Management',
      titleKey: 'admin.tutorials.title',
      descriptionKey: 'admin.tutorials.description'
    }
  },
  {
    path: '/admin/model-market',
    name: 'AdminModelMarket',
    component: () => import('@/views/admin/ModelMarketView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Model Market',
      titleKey: 'nav.modelMarket'
    }
  },
  {
    path: '/admin/proxies',
    name: 'AdminProxies',
    component: () => import('@/views/admin/ProxiesView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Proxy Management',
      titleKey: 'admin.proxies.title',
      descriptionKey: 'admin.proxies.description'
    }
  },
  {
    path: '/admin/redeem',
    name: 'AdminRedeem',
    component: () => import('@/views/admin/RedeemView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Redeem Code Management',
      titleKey: 'admin.redeem.title',
      descriptionKey: 'admin.redeem.description'
    }
  },
  {
    path: '/admin/promo-codes',
    name: 'AdminPromoCodes',
    component: () => import('@/views/admin/PromoCodesView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Promo Code Management',
      titleKey: 'admin.promo.title',
      descriptionKey: 'admin.promo.description'
    }
  },
  {
    path: '/admin/settings',
    name: 'AdminSettings',
    component: () => import('@/views/admin/SettingsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'System Settings',
      titleKey: 'admin.settings.title',
      descriptionKey: 'admin.settings.description'
    }
  },
  {
    path: '/admin/audit-logs',
    name: 'AdminAuditLogs',
    component: () => import('@/views/admin/AuditLogView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Audit Logs',
      titleKey: 'admin.audit.title',
      descriptionKey: 'admin.audit.description'
    }
  },
  {
    path: '/admin/risk-control',
    name: 'AdminRiskControl',
    component: () => import('@/views/admin/RiskControlView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Risk Control',
      titleKey: 'admin.riskControl.title',
      descriptionKey: 'admin.riskControl.description',
      requiresRiskControl: true
    }
  },
  {
    path: '/admin/prompt-audit',
    name: 'AdminPromptAudit',
    component: () => import('@/features/prompt-audit/PromptAuditView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Prompt Audit',
      titleKey: 'admin.promptAudit.title',
      descriptionKey: 'admin.promptAudit.description'
    }
  },
  {
    path: '/admin/usage',
    name: 'AdminUsage',
    component: () => import('@/views/admin/UsageView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Usage Records',
      titleKey: 'admin.usage.title',
      descriptionKey: 'admin.usage.description'
    }
  },
  {
    path: '/admin/tickets',
    name: 'AdminTickets',
    component: () => import('@/views/admin/TicketsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Ticket Management',
      titleKey: 'admin.tickets.title',
      descriptionKey: 'admin.tickets.description'
    }
  },
  {
    path: '/admin/affiliates',
    redirect: '/admin/affiliates/invites'
  },
  {
    path: '/admin/affiliates/invites',
    name: 'AdminAffiliateInvites',
    component: () => import('@/views/admin/affiliates/AdminAffiliateInvitesView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Invite Records',
      titleKey: 'nav.affiliateInviteRecords',
      descriptionKey: 'admin.affiliates.invitesDescription'
    }
  },
  {
    path: '/admin/affiliates/rebates',
    name: 'AdminAffiliateRebates',
    component: () => import('@/views/admin/affiliates/AdminAffiliateRebatesView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Rebate Records',
      titleKey: 'nav.affiliateRebateRecords',
      descriptionKey: 'admin.affiliates.rebatesDescription'
    }
  },
  {
    path: '/admin/affiliates/transfers',
    name: 'AdminAffiliateTransfers',
    component: () => import('@/views/admin/affiliates/AdminAffiliateTransfersView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Transfer Records',
      titleKey: 'nav.affiliateTransferRecords',
      descriptionKey: 'admin.affiliates.transfersDescription'
    }
  },


  // ==================== Payment Admin Routes ====================
  {
    path: '/admin/orders/dashboard',
    name: 'AdminPaymentDashboard',
    component: () => import('@/views/admin/orders/AdminPaymentDashboardView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Payment Dashboard',
      titleKey: 'nav.paymentDashboard',
      requiresPayment: true
    }
  },
  {
    path: '/admin/orders',
    name: 'AdminOrders',
    component: () => import('@/views/admin/orders/AdminOrdersView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Order Management',
      titleKey: 'nav.orderManagement',
      requiresPayment: true
    }
  },
  {
    path: '/admin/orders/invoices',
    name: 'AdminInvoiceRequests',
    component: () => import('@/views/admin/orders/AdminInvoiceRequestsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Invoice Requests',
      titleKey: 'nav.invoiceRequests',
      requiresPayment: true
    }
  },
  {
    path: '/admin/orders/plans',
    name: 'AdminPaymentPlans',
    component: () => import('@/views/admin/orders/AdminPaymentPlansView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Subscription Plans',
      titleKey: 'nav.paymentPlans',
      requiresPayment: true
    }
  },

  // ==================== 404 Not Found ====================
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: () => import('@/views/NotFoundView.vue'),
    meta: {
      title: '404 Not Found'
    }
  }
]

/**
 * Create router instance
 */
const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
  scrollBehavior(_to, _from, savedPosition) {
    // Scroll to saved position when using browser back/forward
    if (savedPosition) {
      return savedPosition
    }
    // Scroll to top for new routes
    return { top: 0 }
  }
})

/**
 * Navigation guard: Authentication check
 */
let authInitialized = false

// 初始化导航加载状态和预加载
const navigationLoading = useNavigationLoadingState()
// 延迟初始化预加载，传入 router 实例
let routePrefetch: ReturnType<typeof useRoutePrefetch> | null = null
const BACKEND_MODE_ALLOWED_PATHS = ['/login', '/key-usage', '/setup', '/payment/result', '/payment/airwallex', '/legal', '/tutorial', '/studio-bridge/session-probe']
const BACKEND_MODE_CALLBACK_PATHS = [
  '/auth/callback',
  '/auth/linuxdo/callback',
  '/auth/oidc/callback',
  '/auth/wechat/callback',
  '/auth/wechat/payment/callback',
]
const BACKEND_MODE_PENDING_AUTH_PATHS = ['/register', '/email-verify']

function sanitizeInternalRedirectPath(value: unknown): string {
  const raw = Array.isArray(value) ? value[0] : value
  if (typeof raw !== 'string') {
    return ''
  }
  const trimmed = raw.trim()
  if (!trimmed || !trimmed.startsWith('/') || trimmed.startsWith('//')) {
    return ''
  }
  return trimmed
}

function isBackendModePublicRouteAllowed(path: string, hasPendingAuthSession: boolean): boolean {
  if (BACKEND_MODE_ALLOWED_PATHS.some((allowedPath) => path === allowedPath || path.startsWith(allowedPath))) {
    return true
  }

  if (BACKEND_MODE_CALLBACK_PATHS.some((callbackPath) => path === callbackPath)) {
    return true
  }

  if (hasPendingAuthSession && BACKEND_MODE_PENDING_AUTH_PATHS.some((allowedPath) => path === allowedPath)) {
    return true
  }

  return false
}

router.beforeEach(async (to, _from, next) => {
  // 开始导航加载状态
  navigationLoading.startNavigation()

  const authStore = useAuthStore()

  // Restore auth state from localStorage on first navigation (page refresh)
  if (!authInitialized) {
    authStore.checkAuth()
    authInitialized = true
  }

  // Set page title
  const appStore = useAppStore()
  // For custom pages, use menu item label as document title
  if (to.name === 'CustomPage') {
    const id = to.params.id as string
    const publicItems = appStore.cachedPublicSettings?.custom_menu_items ?? []
    const adminSettingsStore = useAdminSettingsStore()
    const menuItem = publicItems.find((item) => item.id === id)
      ?? (authStore.isAdmin ? adminSettingsStore.customMenuItems.find((item) => item.id === id) : undefined)
    if (menuItem?.label) {
      const siteName = appStore.siteName || 'Sub2API'
      document.title = `${menuItem.label} - ${siteName}`
    } else {
      document.title = resolveDocumentTitle(to.meta.title, appStore.siteName, to.meta.titleKey as string, appStore.cachedPublicSettings)
    }
  } else if (to.name === 'PelicanTests') {
    const pelicanMetadata = usePelicanMetadataStore()
    if (authStore.isAuthenticated) {
      try { await pelicanMetadata.load(true) } catch { /* unavailable metadata fails closed below for ordinary users */ }
    }
    document.title = `${pelicanMetadata.displayName} - ${appStore.siteName || 'Sub2API'}`
  } else {
    document.title = resolveDocumentTitle(to.meta.title, appStore.siteName, to.meta.titleKey as string, appStore.cachedPublicSettings)
  }

  // Check if route requires authentication
  const requiresAuth = to.meta.requiresAuth !== false // Default to true
  const requiresAdmin = to.meta.requiresAdmin === true

  if (to.name === 'ModelPlaza' || to.name === 'ModelApiReference') {
    if (!appStore.publicSettingsLoaded) {
      try {
        await appStore.fetchPublicSettings()
      } catch (error) {
        console.warn('Failed to load public settings for model plaza', error)
      }
    }
    const modelPlaza = appStore.cachedPublicSettings
    if (!appStore.publicSettingsLoaded || modelPlaza?.model_plaza_enabled !== true) {
      next(authStore.isAuthenticated ? (authStore.isAdmin ? '/admin/dashboard' : '/dashboard') : '/home')
      return
    }
    if (appStore.backendModeEnabled && (!authStore.isAuthenticated || !authStore.isAdmin)) {
      next('/login')
      return
    }
    if (modelPlaza?.model_plaza_require_auth === true && !authStore.isAuthenticated) {
      next({ path: '/login', query: { redirect: to.fullPath } })
      return
    }
  }

  if (to.path === '/setup') {
    try {
      const status = await getSetupStatus()
      if (!status.needs_setup) {
        next(resolveCompletedSetupRedirectPath(authStore.isAuthenticated, authStore.isAdmin))
        return
      }
    } catch {
      // If setup status cannot be determined, keep the setup page reachable.
    }
  }

  // If route doesn't require auth, allow access
  if (!requiresAuth) {
    // If already authenticated and trying to access login/register, redirect to appropriate dashboard
    if (authStore.isAuthenticated && (to.path === '/login' || to.path === '/register')) {
      // In backend mode, non-admin users should NOT be redirected away from login
      // (they are blocked from all protected routes, so redirecting would cause a loop)
      if (appStore.backendModeEnabled && !authStore.isAdmin) {
        next()
        return
      }
      const redirectTo = sanitizeInternalRedirectPath(to.query.redirect)
      if (redirectTo) {
        next(redirectTo)
        return
      }
      // Admin users go to admin dashboard, regular users go to user dashboard
      next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
      return
    }
    // Backend mode: block public pages for unauthenticated users (except login, key-usage, setup)
    if (appStore.backendModeEnabled && !authStore.isAuthenticated) {
      const isAllowed = isBackendModePublicRouteAllowed(to.path, authStore.hasPendingAuthSession)
      if (!isAllowed) {
        next('/login')
        return
      }
    }
    next()
    return
  }

  // Route requires authentication
  if (!authStore.isAuthenticated) {
    // Not authenticated, redirect to login
    next({
      path: '/login',
      query: { redirect: to.fullPath } // Save intended destination
    })
    return
  }

  // Check admin requirement
  if (requiresAdmin && !authStore.isAdmin) {
    // User is authenticated but not admin, redirect to user dashboard
    next('/dashboard')
    return
  }

  if (to.name === 'PelicanTests' && !authStore.isAdmin) {
    const pelicanMetadata = usePelicanMetadataStore()
    if (!pelicanMetadata.loaded || !pelicanMetadata.enabled) {
      next('/dashboard')
      return
    }
  }

  const leaderboardMinimumAccountAgeDays = appStore.cachedPublicSettings?.leaderboard_min_account_age_days
  if (to.meta.requiresLeaderboardAge &&
    typeof leaderboardMinimumAccountAgeDays === 'number' &&
    !hasLeaderboardAccountAge(
      authStore.user?.created_at,
      Date.now(),
      leaderboardMinimumAccountAgeDays,
    )) {
    next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
    return
  }


  // Check payment requirement (internal payment system only)
  if (to.meta.requiresPayment) {
    const paymentEnabled = appStore.cachedPublicSettings?.payment_enabled
    if (paymentEnabled === false) {
      next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
      return
    }
  }

  // /group-buy is the compatibility entry for both the legacy group-buy page
  // and Pixel Cafe. Keep it available when either feature is enabled so the
  // view can select the appropriate experience.
  if (
    to.meta.requiresGroupBuy &&
    !isFeatureFlagEnabled(FeatureFlags.groupBuy) &&
    !isFeatureFlagEnabled(FeatureFlags.pixelCafe)
  ) {
    next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
    return
  }

  if (to.meta.requiresPixelCafe && !isFeatureFlagEnabled(FeatureFlags.pixelCafe)) {
    next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
    return
  }

  if (to.meta.requiresRiskControl) {
    const riskControlEnabled = appStore.cachedPublicSettings?.risk_control_enabled === true
    if (!riskControlEnabled) {
      next(authStore.isAdmin ? '/admin/settings' : '/dashboard')
      return
    }
  }

  if (to.meta.requiresAccountShare && !isFeatureFlagEnabled(FeatureFlags.accountShare)) {
    next(authStore.isAdmin ? '/admin/settings' : '/dashboard')
    return
  }

  if (to.meta.requiresWelfare && !isFeatureFlagEnabled(FeatureFlags.welfare)) {
    next(authStore.isAdmin ? '/admin/settings' : '/dashboard')
    return
  }

  // 简易模式下限制访问某些页面
  if (authStore.isSimpleMode) {
    const restrictedPaths = [
      '/admin/groups',
      '/admin/subscriptions',
      '/admin/redeem',
      '/subscriptions',
      '/welfare',
      '/leaderboard'
    ]

    if (restrictedPaths.some((path) => to.path.startsWith(path))) {
      // 简易模式下访问受限页面,重定向到仪表板
      next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
      return
    }
  }

  // Backend mode: admin gets full access, non-admin blocked
  if (appStore.backendModeEnabled) {
    if (authStore.isAuthenticated && authStore.isAdmin) {
      next()
      return
    }
    const isAllowed = isBackendModePublicRouteAllowed(to.path, authStore.hasPendingAuthSession)
    if (!isAllowed) {
      next('/login')
      return
    }
  }

  // All checks passed, allow navigation
  next()
})

/**
 * Navigation guard: End loading and trigger prefetch
 */
router.afterEach((to) => {
  // 结束导航加载状态
  navigationLoading.endNavigation()

  // 懒初始化预加载（首次导航时创建，传入 router 实例）
  if (!routePrefetch) {
    routePrefetch = useRoutePrefetch(router)
  }
  // 触发路由预加载（在浏览器空闲时执行）
  routePrefetch.triggerPrefetch(to)
})

/**
 * Navigation guard: Error handling
 * Handles dynamic import failures caused by deployment updates
 */
router.onError((error) => {
  console.error('Router error:', error)

  // Check if this is a dynamic import failure (chunk loading error)
  const isChunkLoadError =
    error.message?.includes('Failed to fetch dynamically imported module') ||
    error.message?.includes('Loading chunk') ||
    error.message?.includes('Loading CSS chunk') ||
    error.name === 'ChunkLoadError'

  if (isChunkLoadError) {
    // Avoid infinite reload loop by checking sessionStorage
    const reloadKey = 'chunk_reload_attempted'
    const lastReload = sessionStorage.getItem(reloadKey)
    const now = Date.now()

    // Allow reload if never attempted or more than 10 seconds ago
    if (!lastReload || now - parseInt(lastReload) > 10000) {
      sessionStorage.setItem(reloadKey, now.toString())
      console.warn('Chunk load error detected, reloading page to fetch latest version...')
      window.location.reload()
    } else {
      console.error('Chunk load error persists after reload. Please clear browser cache.')
    }
  }
})

export default router
