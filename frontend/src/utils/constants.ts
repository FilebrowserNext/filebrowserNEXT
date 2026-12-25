const name: string = window.FileBrowser.Name || "File Browser Next";
const disableExternal: boolean = window.FileBrowser.DisableExternal;
const disableUsedPercentage: boolean = window.FileBrowser.DisableUsedPercentage;
const baseURL: string = window.FileBrowser.BaseURL;
const staticURL: string = window.FileBrowser.StaticURL;
const altcha: boolean = window.FileBrowser.Altcha === true;
const signup: boolean = window.FileBrowser.Signup;
const version: string = window.FileBrowser.Version;
const logoURL = `${staticURL}/img/logo.svg`;
const noAuth: boolean = window.FileBrowser.NoAuth;
const authMethod = window.FileBrowser.AuthMethod;
const logoutPage: string = window.FileBrowser.LogoutPage;
const loginPage: boolean = window.FileBrowser.LoginPage;
const theme: UserTheme = window.FileBrowser.Theme;
const enableThumbs: boolean = window.FileBrowser.EnableThumbs;
const resizePreview: boolean = window.FileBrowser.ResizePreview;
const enableExec: boolean = window.FileBrowser.EnableExec;
const tusSettings = window.FileBrowser.TusSettings;
const origin = window.location.origin;
const tusEndpoint = `/api/tus`;
const hideLoginButton = window.FileBrowser.HideLoginButton;
const cacheFolderSizes: boolean =
  window.FileBrowser.CacheFolderSizes === true;
const oidc: {
  enabled: boolean;
  displayName: string;
  allowLocalAuth: boolean;
} = window.FileBrowser.OIDC ?? {
  enabled: false,
  displayName: "SSO",
  allowLocalAuth: false,
};

export {
  name,
  disableExternal,
  disableUsedPercentage,
  baseURL,
  logoURL,
  altcha,
  signup,
  version,
  noAuth,
  authMethod,
  logoutPage,
  loginPage,
  theme,
  enableThumbs,
  resizePreview,
  enableExec,
  tusSettings,
  origin,
  tusEndpoint,
  hideLoginButton,
  cacheFolderSizes,
  oidc,
};
