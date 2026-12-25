import React, { lazy, Suspense, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { Routes, Route, Navigate, useLocation } from 'react-router-dom';
import type { AppDispatch } from '../store';
import { ProtectedRoute, AuthLayout } from '../features/auth/components';
import {
  ensureAuthConfigThunk,
  selectAuthConfigState,
  selectProtectionPlansEnabled,
  selectRbacEnabled,
} from '../features/auth/store/slices/authConfigSlice';
import { useCategoryTabs } from '../features/access-and-permissions/categories/hooks';
import { FeatureErrorBoundary } from '../components/error-boundary';
import FullPageLoader from '../components/display/views/FullPageLoader';
import { NoPermissionCard } from '../components/shared';
import { APP_CONFIGS, APP_ROUTES, HEADER_LAYOUT, MENU_LABELS } from '../constants';
import type { RequiredPermission } from '../interfaces/shared';
import { isEnrollLink, isSignedIn } from '../features/auth/utils';
import { PermissionGate, ACTION_PERMISSIONS } from '../features/auth/hooks';
import { IMAGES_PERMISSIONS } from '../features/images/constants/images';

const { view: viewApplications } = ACTION_PERMISSIONS.applications;
const { view: viewPlans } = ACTION_PERMISSIONS.protectionPlans;
const { view: viewInsights } = ACTION_PERMISSIONS.insights;
const viewImages = IMAGES_PERMISSIONS.VIEW;
const { view: viewRoles } = ACTION_PERMISSIONS.roles;
const { view: viewUsers } = ACTION_PERMISSIONS.users;
const { view: viewGroups } = ACTION_PERMISSIONS.groups;

// Replaces the page: the URL and sidebar entry stay put and the page's requests never fire.
const noAccess = (featureName: string, permission: RequiredPermission) => (
  <NoPermissionCard featureName={featureName} permission={permission} />
);

// home
const Dashboard = lazy(() => import('../features/home/pages/Dashboard'));

// auth
const Login = lazy(() => import('../features/auth/pages/flow/Login'));
const Register = lazy(() => import('../features/auth/pages/flow/Register'));
const GoogleCallback = lazy(() => import('../features/auth/pages/flow/GoogleCallback'));
const AuthRequest = lazy(() => import('../features/bootstrap/pages/AuthRequest'));

// resources
const ApplicationsGlobalView = lazy(() => import('../features/applications/pages/main/GlobalView'));
const ApplicationDetailsView = lazy(
  () => import('../features/applications/pages/details/DetailsView'),
);
const InsightsPage = lazy(() => import('../features/insights/pages/InsightsPage'));
const ImagesPage = lazy(() => import('../features/images/pages/ImagesPage'));
const ImageDetailPage = lazy(() => import('../features/images/pages/ImageDetailPage'));

// access-and-permissions
const RolesMainPage = lazy(() => import('../features/access-and-permissions/roles/pages/MainPage'));
const UsersMainPage = lazy(() => import('../features/access-and-permissions/users/pages/MainPage'));
const GroupsMainPage = lazy(
  () => import('../features/access-and-permissions/groups/pages/MainPage'),
);
const CategoriesPage = lazy(
  () => import('../features/access-and-permissions/categories/pages/CategoriesPage'),
);
const SettingsPage = lazy(() =>
  import('../features/settings').then((m) => ({ default: m.SettingsPage })),
);
const ProtectionPlansMainPage = lazy(() => import('../features/plans/protection/pages/MainPage'));
const ProtectionPlanDetailsView = lazy(
  () => import('../features/plans/protection/pages/details/DetailsView'),
);

const AppRoutes: React.FC = () => {
  const isAuthenticated = isSignedIn();
  const location = useLocation();
  const dispatch: AppDispatch = useDispatch();
  const { initialized: configLoaded } = useSelector(selectAuthConfigState);
  const plansEnabled = useSelector(selectProtectionPlansEnabled);
  const rbacEnabled = useSelector(selectRbacEnabled);
  const hasCategories = useCategoryTabs().tabs.length > 0;
  // Signed-out pages may render before the config answers; they drop out once it says single-admin.
  const publicAccessRoutes = rbacEnabled || !configLoaded;
  useEffect(() => {
    (document.getElementById(APP_CONFIGS.LAYOUT.CONTENT_ID) ?? window).scrollTo({
      top: 0,
      behavior: 'instant',
    });
  }, [location.pathname]);
  // The sign-in page loads the config for a fresh sign-in, a reload loads it here.
  useEffect(() => {
    if (isAuthenticated && !configLoaded) dispatch(ensureAuthConfigThunk());
  }, [dispatch, isAuthenticated, configLoaded]);

  // Held until the config answers, so no route or menu entry flips after it has mounted.
  if (isAuthenticated && !configLoaded)
    return <FullPageLoader minHeight={HEADER_LAYOUT.MIN_HEIGHT} />;

  return (
    <Suspense
      fallback={<FullPageLoader minHeight={isAuthenticated ? HEADER_LAYOUT.MIN_HEIGHT : '100vh'} />}
    >
      <Routes location={location}>
        {/* One layout instance spans both auth routes, so the brand panel is not
            remounted when navigating between login and register. A signed-in browser keeps
            the auth request approval page, which never touches its session. */}
        <Route
          element={
            isAuthenticated &&
            location.pathname !== APP_ROUTES.AUTH_REQUEST &&
            !isEnrollLink(location.pathname, location.search, location.hash) ? (
              <Navigate to={APP_ROUTES.HOME} replace />
            ) : (
              <AuthLayout />
            )
          }
        >
          <Route path={APP_ROUTES.LOGIN} element={<Login />} />
          {publicAccessRoutes && <Route path={APP_ROUTES.REGISTER} element={<Register />} />}
          {publicAccessRoutes && <Route path={APP_ROUTES.AUTH_REQUEST} element={<AuthRequest />} />}
        </Route>
        {publicAccessRoutes && (
          <Route path={APP_ROUTES.GOOGLE_CALLBACK} element={<GoogleCallback />} />
        )}
        <Route
          path={APP_ROUTES.HOME}
          element={
            <ProtectedRoute>
              <Dashboard />
            </ProtectedRoute>
          }
        />
        <Route
          path={APP_ROUTES.APPLICATIONS}
          element={
            <ProtectedRoute>
              <PermissionGate
                requiredScope={viewApplications.scope}
                requiredLevel={viewApplications.level}
                fallback={noAccess(MENU_LABELS.APPLICATIONS, viewApplications)}
              >
                <FeatureErrorBoundary featureName="Applications">
                  <ApplicationsGlobalView />
                </FeatureErrorBoundary>
              </PermissionGate>
            </ProtectedRoute>
          }
        />
        <Route
          path={APP_ROUTES.APPLICATION_DETAILS}
          element={
            <ProtectedRoute>
              <PermissionGate
                requiredScope={viewApplications.scope}
                requiredLevel={viewApplications.level}
                fallback={noAccess(MENU_LABELS.APPLICATIONS, viewApplications)}
              >
                <FeatureErrorBoundary featureName="Application Details">
                  <ApplicationDetailsView />
                </FeatureErrorBoundary>
              </PermissionGate>
            </ProtectedRoute>
          }
        />
        <Route
          path={APP_ROUTES.INSIGHTS}
          element={
            <ProtectedRoute>
              <PermissionGate
                requiredScope={viewInsights.scope}
                requiredLevel={viewInsights.level}
                fallback={noAccess(MENU_LABELS.INSIGHTS, viewInsights)}
              >
                <FeatureErrorBoundary featureName="Insights">
                  <InsightsPage />
                </FeatureErrorBoundary>
              </PermissionGate>
            </ProtectedRoute>
          }
        />
        <Route
          path={APP_ROUTES.IMAGES}
          element={
            <ProtectedRoute>
              <PermissionGate
                requiredScope={viewImages.scope}
                requiredLevel={viewImages.level}
                fallback={noAccess(MENU_LABELS.IMAGES, viewImages)}
              >
                <FeatureErrorBoundary featureName="Inventory">
                  <ImagesPage />
                </FeatureErrorBoundary>
              </PermissionGate>
            </ProtectedRoute>
          }
        />
        <Route
          path={APP_ROUTES.IMAGE_DETAILS}
          element={
            <ProtectedRoute>
              <PermissionGate
                requiredScope={viewImages.scope}
                requiredLevel={viewImages.level}
                fallback={noAccess(MENU_LABELS.IMAGES, viewImages)}
              >
                <FeatureErrorBoundary featureName="Image Details">
                  <ImageDetailPage />
                </FeatureErrorBoundary>
              </PermissionGate>
            </ProtectedRoute>
          }
        />
        {rbacEnabled && (
          <>
            <Route
              path={APP_ROUTES.ROLES}
              element={
                <ProtectedRoute>
                  <PermissionGate
                    requiredScope={viewRoles.scope}
                    requiredLevel={viewRoles.level}
                    fallback={noAccess(MENU_LABELS.ROLES, viewRoles)}
                  >
                    <FeatureErrorBoundary featureName="Roles">
                      <RolesMainPage />
                    </FeatureErrorBoundary>
                  </PermissionGate>
                </ProtectedRoute>
              }
            />
            <Route
              path={APP_ROUTES.USERS}
              element={
                <ProtectedRoute>
                  <PermissionGate
                    requiredScope={viewUsers.scope}
                    requiredLevel={viewUsers.level}
                    fallback={noAccess(MENU_LABELS.USERS, viewUsers)}
                  >
                    <FeatureErrorBoundary key={APP_ROUTES.USERS} featureName="Users">
                      <UsersMainPage />
                    </FeatureErrorBoundary>
                  </PermissionGate>
                </ProtectedRoute>
              }
            />
            <Route
              path={APP_ROUTES.GROUPS}
              element={
                <ProtectedRoute>
                  <PermissionGate
                    requiredScope={viewGroups.scope}
                    requiredLevel={viewGroups.level}
                    fallback={noAccess(MENU_LABELS.GROUPS, viewGroups)}
                  >
                    <FeatureErrorBoundary key={APP_ROUTES.GROUPS} featureName="Groups">
                      <GroupsMainPage />
                    </FeatureErrorBoundary>
                  </PermissionGate>
                </ProtectedRoute>
              }
            />
          </>
        )}
        {/* No permission gate: each type's tab shows its own no-access state. Without RBAC or plans no type remains. */}
        {hasCategories && (
          <Route
            path={APP_ROUTES.CATEGORIES}
            element={
              <ProtectedRoute>
                <FeatureErrorBoundary
                  key={APP_ROUTES.CATEGORIES}
                  featureName={MENU_LABELS.CATEGORIES}
                >
                  <CategoriesPage />
                </FeatureErrorBoundary>
              </ProtectedRoute>
            }
          />
        )}
        {plansEnabled && (
          <>
            <Route
              path={APP_ROUTES.PROTECTION_PLANS}
              element={
                <ProtectedRoute>
                  <PermissionGate
                    requiredScope={viewPlans.scope}
                    requiredLevel={viewPlans.level}
                    action={viewPlans.deny}
                    fallback={noAccess(MENU_LABELS.PROTECTION_PLANS, viewPlans)}
                  >
                    <FeatureErrorBoundary featureName="Protection Plans">
                      <ProtectionPlansMainPage />
                    </FeatureErrorBoundary>
                  </PermissionGate>
                </ProtectedRoute>
              }
            />
            <Route
              path={APP_ROUTES.PROTECTION_PLAN_DETAILS}
              element={
                <ProtectedRoute>
                  <PermissionGate
                    requiredScope={viewPlans.scope}
                    requiredLevel={viewPlans.level}
                    action={viewPlans.deny}
                    fallback={noAccess(MENU_LABELS.PROTECTION_PLANS, viewPlans)}
                  >
                    <FeatureErrorBoundary featureName="Protection Plan Details">
                      <ProtectionPlanDetailsView />
                    </FeatureErrorBoundary>
                  </PermissionGate>
                </ProtectedRoute>
              }
            />
          </>
        )}
        <Route
          path={`${APP_ROUTES.SETTINGS}/*`}
          element={
            <ProtectedRoute>
              <FeatureErrorBoundary featureName="Settings">
                <SettingsPage />
              </FeatureErrorBoundary>
            </ProtectedRoute>
          }
        />
        <Route path="*" element={<Navigate to={APP_ROUTES.HOME} replace />} />
      </Routes>
    </Suspense>
  );
};

export default AppRoutes;
