import type { NextAuthOptions } from "next-auth";
import KeycloakProvider from "next-auth/providers/keycloak";

// Keycloak is the source of truth for users + tenant assignment. We map the
// configured `tenant_id` claim into the session so client code can render
// tenant-scoped data without round-tripping the backend.

export const authOptions: NextAuthOptions = {
  providers: [
    KeycloakProvider({
      clientId: process.env.OIDC_CLIENT_ID!,
      clientSecret: process.env.OIDC_CLIENT_SECRET!,
      issuer: process.env.OIDC_ISSUER!,
    }),
  ],
  session: { strategy: "jwt" },
  callbacks: {
    async jwt({ token, account, profile }) {
      if (account?.access_token) {
        token.accessToken = account.access_token;
        token.idToken = account.id_token;
      }
      // tenant_id and roles are mapped from Keycloak into the ID token
      const p = profile as { tenant_id?: string; roles?: string[] } | undefined;
      if (p?.tenant_id) token.tenantId = p.tenant_id;
      if (p?.roles) token.roles = p.roles;
      return token;
    },
    async session({ session, token }) {
      session.accessToken = token.accessToken as string | undefined;
      session.tenantId = token.tenantId as string | undefined;
      session.roles = (token.roles as string[]) ?? [];
      return session;
    },
  },
};

declare module "next-auth" {
  interface Session {
    accessToken?: string;
    tenantId?: string;
    roles: string[];
  }
}
