import { Navigate, Outlet } from "react-router";
import { useAppContext } from "~/providers/AppProvider";

export default function Maintenance() {
  const { user } = useAppContext();
  if (!user) return <Navigate to="/" replace />;

  return (
    <main className="w-19/20 max-w-[1000px] grow pt-6 sm:pt-12">
      <title>Maintenance - Koito</title>
      <h1 className="mb-4 sm:mb-6">Maintenance</h1>
      <Outlet />
    </main>
  );
}
