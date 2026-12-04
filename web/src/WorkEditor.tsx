import { useState } from 'react';
import { api, type Project, type Task } from './api';
import { FormField, Input, Textarea, Select } from './components';
import { CrmDialog } from './CrmUI';
import { AutomationMessage as Message } from './AutomationUI';
import { errorMessage } from './automation-data';
import { RecordPicker } from './WorkUI';
import { priorities, projectStatuses, taskStatuses } from './work-data';

export function WorkEditor({
  kind,
  record,
  projectId = '',
  initialStatus,
  onClose,
  onSaved,
}: {
  kind: 'project' | 'task';
  record: Project | Task | null;
  projectId?: string;
  initialStatus?: string;
  onClose: () => void;
  onSaved: (keepOpen?: boolean) => void;
}) {
  const project = record && 'name' in record ? record : null;
  const task = record && 'title' in record ? record : null;
  const isProject = kind === 'project';
  const statuses = isProject ? projectStatuses : taskStatuses;

  const initialFields = () => ({
    name: project?.name ?? task?.title ?? '',
    description: record?.description ?? '',
    status: record?.status ?? initialStatus ?? (isProject ? 'planning' : 'open'),
    priority: record?.priority ?? 'normal',
    due_date: task?.due_date?.slice(0, 10) ?? '',
    start_date: project?.start_date?.slice(0, 10) ?? '',
    end_date: project?.end_date?.slice(0, 10) ?? '',
    progress: String(project?.progress ?? 0),
    company_id: project?.company_id ?? '',
    project_id: task?.project_id ?? projectId,
    owner_id: project?.owner_id ?? '',
    assignee_id: task?.assignee_id ?? '',
    related_type: task?.related_type ?? '',
    related_id: task?.related_id ?? '',
  });

  const [fields, setFields] = useState(initialFields);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  function update(key: keyof typeof fields, value: string) {
    setFields((previous) => ({ ...previous, [key]: value }));
    setErrors((previous) => ({ ...previous, [key]: '' }));
  }

  async function save(addAnother = false) {
    if (saving) return;
    const validation: Record<string, string> = {};
    if (!fields.name.trim()) validation.name = `Enter a ${kind === 'project' ? 'project name' : 'task title'}.`;
    if (isProject && fields.start_date && fields.end_date && fields.start_date > fields.end_date) {
      validation.end_date = 'End date must be on or after the start date.';
    }
    const progress = Number(fields.progress);
    if (isProject && (!Number.isInteger(progress) || progress < 0 || progress > 100)) {
      validation.progress = 'Enter a whole number from 0 to 100.';
    }
    if (!isProject && !!fields.related_type !== !!fields.related_id) {
      validation.related_id = 'Choose both a record type and ID, or leave both empty.';
    }
    setErrors(validation);
    if (Object.keys(validation).length) {
      window.requestAnimationFrame(() => document.querySelector<HTMLElement>('dialog[open] [aria-invalid=true]')?.focus());
      return;
    }

    setSaving(true);
    setError('');
    try {
      if (isProject) {
        const data = {
          name: fields.name.trim(),
          description: fields.description,
          status: fields.status,
          priority: fields.priority,
          company_id: fields.company_id,
          owner_id: fields.owner_id,
          start_date: fields.start_date,
          end_date: fields.end_date,
          progress,
          custom_fields: record?.custom_fields ?? {},
        };
        if (record) await api.projects.update(record.id, data);
        else await api.projects.create(data);
      } else {
        const data = {
          title: fields.name.trim(),
          description: fields.description,
          status: fields.status,
          priority: fields.priority,
          due_date: fields.due_date,
          project_id: fields.project_id,
          assignee_id: fields.assignee_id,
          related_type: fields.related_type,
          related_id: fields.related_id,
          custom_fields: record?.custom_fields ?? {},
        };
        if (record) await api.tasks.update(record.id, data);
        else await api.tasks.create(data);
      }

      if (!record && addAnother) {
        setFields({
          ...initialFields(),
          name: '',
          description: '',
          due_date: '',
          start_date: '',
          end_date: '',
          progress: '0',
          related_type: '',
          related_id: '',
        });
        setErrors({});
        onSaved(true);
      } else {
        onSaved(false);
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <CrmDialog
      isOpen
      onClose={onClose}
      title={`${record ? 'Edit' : 'Create'} ${isProject ? 'Project' : 'Task'}`}
      variant="drawer"
      busy={saving}
    >
      <form
        className="hs-drawer-form"
        onSubmit={(e) => {
          e.preventDefault();
          void save(false);
        }}
        noValidate
      >
        <div className="hs-drawer-body">
          {error && <Message message={error} error />}
          <FormField label={isProject ? 'Project name' : 'Task title'} error={errors.name} required>
            <Input
              value={fields.name}
              onChange={(e) => update('name', e.target.value)}
              placeholder={isProject ? 'e.g. Customer onboarding' : 'e.g. Review the proposal'}
              disabled={saving}
            />
          </FormField>

          <FormField label="Status">
            <Select value={fields.status} onChange={(e) => update('status', e.target.value)} disabled={saving}>
              {!Object.keys(statuses).includes(fields.status) && <option value={fields.status}>{fields.status}</option>}
              {Object.entries(statuses).map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </Select>
          </FormField>

          <FormField label="Priority">
            <Select value={fields.priority} onChange={(e) => update('priority', e.target.value)} disabled={saving}>
              {!Object.keys(priorities).includes(fields.priority) && <option>{fields.priority}</option>}
              {Object.entries(priorities).map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </Select>
          </FormField>

          {isProject ? (
            <>
              <RecordPicker kind="company" value={fields.company_id} onChange={(id) => update('company_id', id)} label="Company" disabled={saving} />
              <FormField label="Start date">
                <Input type="date" value={fields.start_date} onChange={(e) => update('start_date', e.target.value)} disabled={saving} />
              </FormField>
              <FormField label="End date" error={errors.end_date}>
                <Input type="date" value={fields.end_date} onChange={(e) => update('end_date', e.target.value)} disabled={saving} />
              </FormField>
              <FormField label="Progress (%)" error={errors.progress}>
                <Input type="number" min={0} max={100} step={1} value={fields.progress} onChange={(e) => update('progress', e.target.value)} disabled={saving} />
              </FormField>
            </>
          ) : (
            <>
              <FormField label="Due date">
                <Input type="date" value={fields.due_date} onChange={(e) => update('due_date', e.target.value)} disabled={saving} />
              </FormField>
              <RecordPicker kind="project" value={fields.project_id} onChange={(id) => update('project_id', id)} label="Project" disabled={saving} />
            </>
          )}

          <FormField label="Description">
            <Textarea value={fields.description} onChange={(e) => update('description', e.target.value)} placeholder="Add context..." rows={3} disabled={saving} />
          </FormField>

          <details
            className="hs-drawer-more"
            open={!isProject && Boolean(errors.related_id || fields.related_type || fields.related_id) || undefined}
          >
            <summary>{isProject ? 'Ownership' : 'Assignment & CRM reference'}</summary>
            <div className="hs-drawer-more-fields">
              <FormField label={isProject ? 'Owner ID' : 'Assignee ID'} helpText="Workspace member identifier.">
                <Input
                  value={isProject ? fields.owner_id : fields.assignee_id}
                  onChange={(e) => update(isProject ? 'owner_id' : 'assignee_id', e.target.value)}
                  disabled={saving}
                />
              </FormField>
              {!isProject && (
                <>
                  <FormField label="Related record type">
                    <Select value={fields.related_type} onChange={(e) => update('related_type', e.target.value)} disabled={saving}>
                      <option value="">None</option>
                      {['lead', 'contact', 'deal', 'company', 'project'].map((value) => (
                        <option key={value}>{value}</option>
                      ))}
                    </Select>
                  </FormField>
                  <FormField label="Related record ID" error={errors.related_id}>
                    <Input value={fields.related_id} onChange={(e) => update('related_id', e.target.value)} disabled={saving} />
                  </FormField>
                </>
              )}
            </div>
          </details>
          {errors.related_id && <p className="au-field-error" role="alert">{errors.related_id}</p>}
        </div>

        <div className="hs-drawer-footer">
          <button type="submit" className="hs-btn-create" disabled={saving}>
            {saving ? 'Saving...' : record ? 'Save' : 'Create'}
          </button>
          {!record && (
            <button type="button" className="hs-btn-secondary" onClick={() => void save(true)} disabled={saving}>
              Create and add another
            </button>
          )}
          <button type="button" className="hs-btn-secondary" onClick={onClose} disabled={saving}>
            Cancel
          </button>
        </div>
      </form>
    </CrmDialog>
  );
}
