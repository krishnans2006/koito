import { Navigate, NavLink, Outlet } from "react-router";
import { useAppContext } from "~/providers/AppProvider";

export default function Maintenance() {
  const { user } = useAppContext();
  if (!user) return <Navigate to="/" replace />;

  return (
    <main className="w-19/20 max-w-[1000px] grow pt-6 sm:pt-12">
      <title>Maintenance - Koito</title>
      <h1 className="mb-4 text-3xl! leading-tight! sm:mb-6 lg:text-5xl!">Maintenance</h1>
      <nav aria-label="Maintenance views" className="mb-4 flex gap-6">
        <NavLink to="/maintenance" end className="period-selector uppercase py-2">
          Untagged
        </NavLink>
        <NavLink to="/maintenance/hidden" className="period-selector uppercase py-2">
          Hidden
        </NavLink>
        <NavLink to="/maintenance/mapped" className="period-selector uppercase py-2">
          Mapped
        </NavLink>
      </nav>
      <Outlet />
    </main>
  );
}
