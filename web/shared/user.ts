// Le compte connecté tel que l'API le renvoie (GET /api/auth/me) : le même type pour le serveur web et pour les pages.
export interface SessionUser { id: string; email: string; display_name: string; admin: boolean; pending: boolean; groups: { id: string; name: string }[]; hidden_views?: string[] }
