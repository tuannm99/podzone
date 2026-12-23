import {
  GeneratedForm,
  GeneratedList,
  RecordWorkspace,
  useNavigationAdapter,
} from "@metap/platform-ui";
import { useParams } from "react-router-dom";

/** The screens that platform-ui makes from the metadata of an entity. */

function useRecordParams() {
  const { entity = "", id = "" } = useParams();
  return { entity, id };
}

// The key starts a screen afresh for another entity or record.

export function RecordListPage() {
  const { entity } = useRecordParams();
  return <GeneratedList key={entity} entityName={entity} />;
}

export function RecordPage() {
  const { entity, id } = useRecordParams();
  return <RecordWorkspace key={id} entityName={entity} id={id} />;
}

export function NewRecordPage() {
  const { entity } = useRecordParams();
  const nav = useNavigationAdapter();
  return (
    <GeneratedForm
      key={entity}
      entityName={entity}
      onSaved={(record) => nav.navigate(nav.toRecordDetail(entity, record.id))}
    />
  );
}

export function EditRecordPage() {
  const { entity, id } = useRecordParams();
  const nav = useNavigationAdapter();
  return (
    <GeneratedForm
      key={id}
      entityName={entity}
      recordId={id}
      onSaved={() => nav.navigate(nav.toRecordDetail(entity, id))}
    />
  );
}
