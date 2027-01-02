import {
  AlertTriangle,
  Map,
  FileInput,
  Play,
  BarChart3,
  FileOutput,
  Settings,
  Home,
} from "lucide-react";
import { Link, matchPath, useLocation, useMatch } from "react-router";
import type { LucideIcon } from "lucide-react";
import { useProjectStatus } from "@/api/hooks";
import { useReshapeLost } from "@/model/reshapes-on-their-way";
import { Button } from "@/ui/components/button";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
} from "@/ui/components/sidebar";
import { Separator } from "@/ui/components/separator";
import { cn } from "@/ui/lib/utils";
import { ThemeToggle } from "@/ui/theme-toggle";
import { LanguageToggle } from "@/ui/language-toggle";
import { SaveStatus } from "@/ui/save-status";
import { ModeChip } from "@/ui/mode-chip";
import { MAIN_CONTENT_ID } from "@/ui/main-content";
import { m } from "@/i18n/messages";

interface NavEntry {
  title: () => string;
  icon: LucideIcon;
  path: string;
  /**
   * The route pattern this entry answers "is this the current page?" with,
   * when the link target alone does not describe it. It mirrors
   * `routes.tsx`, so the rail lights for exactly the URLs that render the
   * section and for no others: a bare prefix match would also claim
   * `/settings/typo` and `/results/a/b`, which the catch-all renders as the
   * not-found page. Defaults to `path`, matched whole.
   */
  match?: string;
}

const projectNav: NavEntry = {
  title: m.page_title_project,
  icon: Home,
  path: "/",
  // Needs no `match`: the pattern is matched whole, so "/" is current for "/"
  // alone. As a prefix it would be the current page on every route.
};

const importNav: NavEntry = {
  title: m.nav_import,
  icon: FileInput,
  path: "/import",
};

const MAP_PATH = "/model";

const navMain: NavEntry[] = [
  projectNav,
  { title: m.nav_model, icon: Map, path: MAP_PATH },
  importNav,
  { title: m.nav_run, icon: Play, path: "/run" },
  // The two parameterised sections: `/results` and `/results/<id>` are the
  // section, `/results/a/b` is not.
  {
    title: m.nav_results,
    icon: BarChart3,
    path: "/results",
    match: "/results/:runId?",
  },
  {
    title: m.nav_export,
    icon: FileOutput,
    path: "/export",
    match: "/export/:runId?",
  },
];

const navFooter: NavEntry[] = [
  { title: m.nav_settings, icon: Settings, path: "/settings" },
];

/**
 * A rail link, and the one place the "is this the current page?" question is
 * answered. `useMatch` matches the pattern whole and on segment boundaries, so
 * `/results/:runId?` is current for `/results` and `/results/<id>` but for
 * neither `/results-archive` nor `/results/a/b` — an equality test marked the
 * run URL as nothing, and a prefix match marks the not-found page as Results.
 * It is a hook, which is why this is a component rather than a helper called
 * inside `.map()`.
 */
function NavItem({ item }: { item: NavEntry }) {
  const match = useMatch(item.match ?? item.path);
  const current = match !== null;
  return (
    <SidebarMenuItem>
      <SidebarMenuButton asChild isActive={current}>
        <Link to={item.path} aria-current={current ? "page" : undefined}>
          <item.icon className="h-4 w-4" />
          <span>{item.title()}</span>
        </Link>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}

function AppSidebar() {
  const project = useProjectStatus();
  const showWorkspaceNav = project.data != null;
  // Named entries, not an index range: with `navMain.slice(1, 2)` here,
  // inserting a rail item silently re-aimed the no-project rail at whatever
  // landed at index 1.
  // With no project there is nothing to model, run or export — but the project
  // page and the importer are exactly what the user needs.
  const workspaceNav = showWorkspaceNav ? navMain : [projectNav, importNav];

  // One <nav> landmark holds the logo, the workspace links and the footer
  // links, so nothing in the rail sits outside a landmark (axe `region`).
  return (
    <Sidebar collapsible="icon">
      <nav
        aria-label={m.nav_primary_label()}
        className="flex h-full min-h-0 w-full flex-col"
      >
        <SidebarHeader className="border-b border-sidebar-border px-4 py-3">
          <div className="flex items-center gap-2">
            <div className="flex h-7 w-7 items-center justify-center rounded-md bg-primary text-primary-foreground text-xs font-bold">
              AQ
            </div>
            <span className="text-sm font-semibold tracking-tight group-data-[collapsible=icon]:hidden">
              AconiQ
            </span>
          </div>
        </SidebarHeader>

        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupLabel>{m.section_workspace()}</SidebarGroupLabel>
            <SidebarGroupContent>
              <SidebarMenu>
                {workspaceNav.map((item) => (
                  <NavItem key={item.path} item={item} />
                ))}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        </SidebarContent>

        <SidebarFooter>
          <SidebarGroup>
            <SidebarGroupContent>
              <SidebarMenu>
                {navFooter.map((item) => (
                  <NavItem key={item.path} item={item} />
                ))}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        </SidebarFooter>
      </nav>
    </Sidebar>
  );
}

function PageTitle() {
  const location = useLocation();
  // The same matcher the rail uses, so the heading and the current link can
  // never disagree. An equality lookup titled every parameterised path
  // "Workspace" the moment a run id appeared in the URL.
  const allNav = [...navMain, ...navFooter];
  const current = allNav.find((item) =>
    matchPath(item.match ?? item.path, location.pathname),
  );
  return (
    <h1 className="text-sm font-medium text-muted-foreground">
      {current ? current.title() : m.nav_workspace()}
    </h1>
  );
}

/**
 * Says on the pages without the map that the model did not take a drag. The map
 * names each (`map/reshape-failure-notice.tsx`), and only there can it be closed.
 *
 * In a narrow header it has a row of its own, in a wide one the room between the
 * title and the buttons.
 */
function LostReshapeNotice({ shown }: { shown: boolean }) {
  return (
    <div
      className={
        shown
          ? "order-last flex basis-full items-center gap-2 pb-2 text-xs text-warning @5xl:order-none @5xl:min-w-0 @5xl:flex-1 @5xl:justify-end @5xl:pb-0"
          : "absolute"
      }
    >
      {shown ? (
        <AlertTriangle className="size-3.5 shrink-0" aria-hidden />
      ) : null}
      {/* There before its text, so that the text is announced, and not again
          between two pages without the map: both stay as they are. */}
      <span role="status">{shown ? m.msg_reshape_lost() : null}</span>
      {shown ? (
        <Button asChild size="sm" variant="outline" className="h-7 text-xs">
          <Link to={MAP_PATH}>{m.action_go_to_map()}</Link>
        </Button>
      ) : null}
    </div>
  );
}

/** The id the skip link targets; the content wrapper below carries it. */

export function AppShell({ children }: { children: React.ReactNode }) {
  const onMap = useMatch(MAP_PATH) !== null;
  const lost = useReshapeLost() && !onMap;
  return (
    <SidebarProvider>
      {/* First focusable element in the document: keyboard users jump past
          the rail to the page. Visually hidden until it has focus. */}
      <a
        href={`#${MAIN_CONTENT_ID}`}
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-background focus:px-3 focus:py-2 focus:ring-2 focus:ring-ring"
      >
        {m.action_skip_to_content()}
      </a>
      <AppSidebar />
      {/* SidebarInset is the document's one <main>; the wrapper below is a
          plain div so no second main landmark nests inside it. */}
      <SidebarInset>
        {/* One row of a fixed height. Only the sentence about a lost drag makes
            it wrap, where it is narrow. */}
        <header
          className={cn(
            "flex shrink-0 items-center gap-2 border-b px-4",
            lost ? "@container min-h-12 flex-wrap py-0.5" : "h-12",
          )}
        >
          <SidebarTrigger className="-ml-1" />
          <Separator orientation="vertical" className="mr-2 h-4" />
          <div
            className={
              lost ? "contents" : "flex flex-1 items-center justify-between"
            }
          >
            <PageTitle />
            <LostReshapeNotice shown={lost} />
            <div
              className={cn(
                "ml-auto flex items-center gap-1",
                lost && "flex-wrap justify-end",
              )}
            >
              {/* Leftmost: SaveStatus renders nothing in browser mode, and a
                  chip that moved with the mode would be worse than one
                  anchored to the cluster's edge. */}
              <ModeChip />
              <SaveStatus reshapeLost={lost} />
              <LanguageToggle />
              <ThemeToggle />
            </div>
          </div>
        </header>
        <div
          id={MAIN_CONTENT_ID}
          tabIndex={-1}
          className="flex flex-1 flex-col outline-none"
        >
          {children}
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}
