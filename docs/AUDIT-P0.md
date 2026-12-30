# Audit TG-P0 du fork Telegram

## Références

- Base du plugin relue `edcb4068d66b430967ba608785d012bd479f6484`, confirmée par `git_status` de Kandev Dev Tools. Le manifeste déclare la version `0.1.6`, `api_version: 1` et `min_kandev_version: 0.95.0`. (`manifest.yaml:4`, `manifest.yaml:5`, `manifest.yaml:14`)
- Le dépôt épingle `2d93502c256780e1f3d9df4348dafbd97b584188` et requiert Go `1.26.0`. Le module `github.com/kandev/kandev` est remplacé localement par `../kandev/apps/backend`. (`.kandev-sdk-ref:1`, `go.mod:3`, `go.mod:6`, `go.mod:35`)
- Le manifeste déclare les événements listés ci-dessous, `state: true`, `agent_invoke: true`, `api_read` sur `workspaces`, `workflows`, `repositories`, `tasks` et `interactions`, et `api_write` sur `tasks`. (`manifest.yaml:25`, `manifest.yaml:31`, `manifest.yaml:32`, `manifest.yaml:33`, `manifest.yaml:34`, `manifest.yaml:35`)

## Interfaces du SDK

Les chemins `pkg/pluginsdk/`, `proto/kandev/plugin/v1/` et `internal/` sont relatifs à `apps/backend` du checkout SDK `2d93502c256780e1f3d9df4348dafbd97b584188`. Les contrôles côté hôte décrivent les sources de ce checkout. Leur présence dans l’instance Kandev déclarée fait l’objet de la réserve de compatibilité ci-dessous.

### Interface Host

`Host` est injecté dans le plugin par le SDK et les appels distants transitent par le service gRPC `Host`. Les capacités listées s’appliquent à l’opération appelée, y compris lorsque l’accesseur lui-même est toujours retourné. (`pkg/pluginsdk/host.go:29–36`, `proto/kandev/plugin/v1/plugin.proto:66`, `internal/plugins/host_data.go:222–236`)

| Signature Go | Capability et preuve |
| --- | --- |
| `GetState(ctx context.Context, scope, scopeID, key string) (value map[string]any, found bool, err error)` (`pkg/pluginsdk/host.go:39`) | `state` (`internal/plugins/host.go:172`) |
| `SetState(ctx context.Context, scope, scopeID, key string, value map[string]any) error` (`pkg/pluginsdk/host.go:42`) | `state` (`internal/plugins/host.go:187`) |
| `DeleteState(ctx context.Context, scope, scopeID, key string) error` (`pkg/pluginsdk/host.go:46`) | `state` (`internal/plugins/host.go:198`) |
| `ListState(ctx context.Context, scope, scopeID string) ([]StateEntry, error)` (`pkg/pluginsdk/host.go:49`) | `state` (`internal/plugins/host.go:205`) |
| `GetConfig(ctx context.Context) (map[string]any, error)` (`pkg/pluginsdk/host.go:57`) | Sans capability (`pkg/pluginsdk/host.go:54`) |
| `RevealSecret(ctx context.Context, ref string) (string, error)` (`pkg/pluginsdk/host.go:63`) | `secrets` (`internal/plugins/host.go:338`) |
| `GetSecret(ctx context.Context, key string) (value string, found bool, err error)` (`pkg/pluginsdk/host.go:68`) | `secrets` (`pkg/pluginsdk/host.go:67`) |
| `SetSecret(ctx context.Context, key, value string) error` (`pkg/pluginsdk/host.go:75`) | `secrets` (`pkg/pluginsdk/host.go:74`) |
| `DeleteSecret(ctx context.Context, key string) error` (`pkg/pluginsdk/host.go:79`) | `secrets` (`pkg/pluginsdk/host.go:78`) |
| `EmitEvent(ctx context.Context, name string, payload map[string]any) error` (`pkg/pluginsdk/host.go:82`) | Aucune vérification de capability à l'émission dans cet hôte (`internal/plugins/host.go:350–356`) |
| `Tasks() TaskReader` (`pkg/pluginsdk/host.go:86`) | Contrôles par méthode ci-dessous |
| `Sessions() SessionReader` (`pkg/pluginsdk/host.go:90`) | `api_read:sessions` (`internal/plugins/host_data.go:231`) |
| `Workspaces() WorkspaceReader` (`pkg/pluginsdk/host.go:94`) | `api_read:workspaces` (`internal/plugins/host_data.go:241`) |
| `Workflows() WorkflowReader` (`pkg/pluginsdk/host.go:98`) | `api_read:workflows` (`internal/plugins/host_data.go:251`) |
| `AgentProfiles() AgentProfileReader` (`pkg/pluginsdk/host.go:102`) | `api_read:agent_profiles` (`internal/plugins/host_data.go:261`) |
| `Repositories() RepositoryReader` (`pkg/pluginsdk/host.go:106`) | `api_read:repositories` (`internal/plugins/host_data.go:281`) |
| `Messages() MessageReader` (`pkg/pluginsdk/host.go:112`) | Contrôles indépendants de lecture et d’écriture ci-dessous |
| `InvokeUtilityAgent(ctx context.Context, prompt string, options ...UtilityAgentOptions) (string, error)` (`pkg/pluginsdk/host.go:119`) | `agent_invoke` (`pkg/pluginsdk/host.go:117`) |

### Gestionnaires de données et extensions historiques

Accesseurs optionnels hors de l’interface de base : `ExecutorProfiles() ExecutorProfileReader`, `PluginOwnedTaskTrees() PluginOwnedTaskTreeManager`, `AgentConversations() AgentConversationManager`, `Transitions() TransitionHistoryReader` et `Interactions() InteractionAccessor`. Leurs méthodes et leurs contrôles figurent ci-dessous. (`pkg/pluginsdk/host.go:196–210`, `pkg/pluginsdk/host.go:242–263`, `pkg/pluginsdk/host.go:271–303`, `pkg/pluginsdk/transition_history.go:38–48`, `pkg/pluginsdk/interactions.go:124–133`)


#### Tâches

| Signature Go | Capability et preuve |
| --- | --- |
| `List(ctx context.Context, filter TaskFilter, page Page) ([]Task, *PageInfo, error)` (`pkg/pluginsdk/host.go:137`) | `api_read:tasks` (`internal/plugins/host_data.go:382`) |
| `Get(ctx context.Context, id string) (*Task, error)` (`pkg/pluginsdk/host.go:140`) | `api_read:tasks` (`internal/plugins/host_data.go:441`) |
| `Create(ctx context.Context, in CreateTaskInput) (*Task, error)` (`pkg/pluginsdk/host.go:145`) | `api_write:tasks` (`internal/plugins/host_write.go:297`) |
| `Update(ctx context.Context, in UpdateTaskInput) (*Task, error)` (`pkg/pluginsdk/host.go:151`) | `api_write:tasks` (`internal/plugins/host_write.go:366`) |
| `Move(ctx context.Context, in MoveTaskInput) (*MoveTaskOutcome, error)` (`pkg/pluginsdk/host.go:157`) | `api_write:tasks` (`internal/plugins/host_write.go:415`) |

#### Sessions, espaces et workflows

| Signature Go | Capability et preuve |
| --- | --- |
| `List(ctx context.Context, filter SessionFilter, page Page) ([]Session, *PageInfo, error)` (`pkg/pluginsdk/host.go:164`) | `api_read:sessions` (`internal/plugins/host_data.go:231`) |
| `CodeStats(ctx context.Context, filter SessionFilter, page Page) ([]SessionCodeStats, *PageInfo, error)` (`pkg/pluginsdk/host.go:169`) | `api_read:sessions` (`internal/plugins/host_data.go:231`) |
| `List(ctx context.Context, page Page) ([]Workspace, *PageInfo, error)` (`pkg/pluginsdk/host.go:175`) | `api_read:workspaces` (`internal/plugins/host_data.go:241`) |
| `List(ctx context.Context, workspaceID string, page Page) ([]Workflow, *PageInfo, error)` (`pkg/pluginsdk/host.go:182`) | `api_read:workflows` (`internal/plugins/host_data.go:251`) |
| `ListSteps(ctx context.Context, workflowID string) ([]WorkflowStep, error)` (`pkg/pluginsdk/host.go:185`) | `api_read:workflows` (`internal/plugins/host_data.go:251`) |

#### Profils et dépôts

| Signature Go | Capability et preuve |
| --- | --- |
| `List(ctx context.Context, page Page) ([]AgentProfile, *PageInfo, error)` (`pkg/pluginsdk/host.go:191`) | `api_read:agent_profiles` (`internal/plugins/host_data.go:261`) |
| `List(ctx context.Context, workspaceID string, page Page) ([]Repository, *PageInfo, error)` (`pkg/pluginsdk/host.go:217`) | `api_read:repositories` (`internal/plugins/host_data.go:281`) |

#### Messages et profils d’exécuteurs

| Signature Go | Capability et preuve |
| --- | --- |
| `List(ctx context.Context, filter MessageFilter, page Page) ([]Message, *PageInfo, error)` (`pkg/pluginsdk/host.go:228`) | `api_read:messages` (`internal/plugins/host_data.go:665`) |
| `Send(ctx context.Context, taskID, sessionID, text string) (*MessageDispatch, error)` (`pkg/pluginsdk/host.go:235`) | `api_write:messages` (`internal/plugins/host_write.go:758`) |
| `List(ctx context.Context, page Page) ([]ExecutorProfile, *PageInfo, error)` (`pkg/pluginsdk/host.go:201`) | `api_read:executor_profiles` (`internal/plugins/host_data.go:271`) |

#### Arbres de tâches et conversations

| Signature Go | Capability et preuve |
| --- | --- |
| `Preview(ctx context.Context, rootTaskID string) ([]Task, error)` (`pkg/pluginsdk/host.go:247`) | `api_write:tasks` (`internal/plugins/host_write.go:707`) et périmètre de provenance |
| `Delete(ctx context.Context, rootTaskID string) ([]string, error)` (`pkg/pluginsdk/host.go:251`) | Refus d’office dans cet hôte (`internal/plugins/host_write.go:703`) |
| `Ensure(ctx context.Context, spec AgentConversationSpec) (AgentConversationDescriptor, string, error)` (`pkg/pluginsdk/host.go:286`) | `agent_conversation` (`internal/plugins/host_agent_conversations.go:82`) |
| `Dispatch(ctx context.Context, workspaceID, conversationKey, text, occurrenceKey string) (AgentConversationDispatch, error)` (`pkg/pluginsdk/host.go:295`) | `agent_conversation` (`internal/plugins/host_agent_conversations.go:82`) |
| `Delete(ctx context.Context, workspaceID, conversationKey string) (int32, error)` (`pkg/pluginsdk/host.go:299`) | `agent_conversation` (`internal/plugins/host_agent_conversations.go:82`) |

#### Historique des transitions

| Signature Go | Capability et preuve |
| --- | --- |
| `ListTask(ctx context.Context, taskID string, page Page) ([]TaskStepTransition, *PageInfo, error)` (`pkg/pluginsdk/transition_history.go:34`) | `api_read:tasks` (`internal/plugins/host_data_transitions.go:22`) |
| `ListWorkflowGroups(ctx context.Context, workflowID string, page Page) ([]WorkflowTransitionGroup, *PageInfo, error)` (`pkg/pluginsdk/transition_history.go:35`) | `api_read:tasks` (`internal/plugins/host_data_transitions.go:53`) et `api_read:workflows` (`internal/plugins/host_data_transitions.go:56`) |

#### Accesseur d’interactions

| Signature Go | Capability et preuve |
| --- | --- |
| `ListPending(ctx context.Context, filter InteractionFilter, page Page) ([]Interaction, *PageInfo, error)` (`pkg/pluginsdk/interactions.go:137`) | `api_read:interactions` (`internal/plugins/host_interactions.go:87`) |
| `Get(ctx context.Context, id string) (*Interaction, error)` (`pkg/pluginsdk/interactions.go:142`) | `api_read:interactions` (`internal/plugins/host_interactions.go:119`) |
| `RespondToPermission(ctx context.Context, in PermissionResponse) (*Interaction, error)` (`pkg/pluginsdk/interactions.go:147`) | `api_write:interactions` vérifié, puis refus systématique (`internal/plugins/host_interactions.go:151–155`) |
| `AnswerClarification(ctx context.Context, in ClarificationResponse) (*Interaction, error)` (`pkg/pluginsdk/interactions.go:152`) | `api_write:interactions` vérifié, puis refus systématique (`internal/plugins/host_interactions.go:151–155`) |
| `CancelClarification(ctx context.Context, id, reason string) (*Interaction, error)` (`pkg/pluginsdk/interactions.go:157`) | `api_write:interactions` vérifié, puis refus systématique (`internal/plugins/host_interactions.go:151–155`) |

### Extensions Exact et interfaces de fournisseurs

`HostV2` détecte l’interface additive `ExactHost`. `GetCapabilityContext` expose les opérations, leurs capacités et leur disponibilité pour un workspace. Le registre et l’admission côté hôte font intervenir la capacité approuvée, le périmètre et les services câblés. (`pkg/pluginsdk/exact.go:9–30`, `pkg/pluginsdk/exact.go:310–322`, `internal/plugins/host_exact.go:158–175`, `internal/plugins/host_exact.go:230–256`, `internal/plugins/host_exact_queries.go:75`)

Les accesseurs Exact exposent `ExactQueries() ExactQueryManager`, `ExecutionCommands() ExactExecutionCommandManager`, `ExactInteractionCommands() ExactInteractionCommandManager`, `TaskCommands() ExactTaskCommandManager`, `TaskManagementClaims() ExactTaskManagementClaimCommandManager`, `TaskCompletionGates() ExactTaskCompletionGateCommandManager`, `WorkspaceAdministration() ExactWorkspaceAdministrationManager`, `SourceIssueWriteback() ExactSourceIssueWritebackManager` et `ManagedConversationSchedules() ManagedConversationScheduleManager`. Les règles s’appliquent aux opérations ci-dessous. (`pkg/pluginsdk/exact_queries.go:346`, `pkg/pluginsdk/exact_execution.go:108–113`, `pkg/pluginsdk/exact_tasks.go:240–250`, `pkg/pluginsdk/exact_tasks.go:315–320`, `pkg/pluginsdk/exact_workspace_admin.go:156–160`, `pkg/pluginsdk/exact_source_writeback.go:74–78`, `pkg/pluginsdk/managed_automation_schedules.go:85–89`)


#### HostV2

| Signature Go | Capability et preuve |
| --- | --- |
| `GetCapabilityContext(ctx context.Context, workspaceID string) (*CapabilityContext, error)` (`pkg/pluginsdk/exact.go:312`) | Aucune capability dédiée dans le registre (`internal/plugins/host_exact.go:69`) |
| `UpdateTaskExact(ctx context.Context, input ExactTaskUpdate) (*CommandResult, *Task, error)` (`pkg/pluginsdk/exact.go:313`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:70`) |
| `ManagedAgentConversations() ManagedAgentConversationManager` (`pkg/pluginsdk/exact.go:314`) | Contrôles par méthode ci-dessous |

#### Conversations gérées

| Signature Go | Capability et preuve |
| --- | --- |
| `Ensure(ctx context.Context, spec ManagedAgentConversationSpec) (*CommandResult, ManagedAgentConversationDescriptor, error)` (`pkg/pluginsdk/exact.go:296`) | `host.v2.write:managed_agent_conversations` (`internal/plugins/host_exact.go:105`) |
| `Get(ctx context.Context, query ManagedAgentConversationQuery) (ManagedAgentConversationDescriptor, error)` (`pkg/pluginsdk/exact.go:297`) | `host.v2.read:managed_agent_conversations` (`internal/plugins/host_exact.go:106`) |
| `List(ctx context.Context, query ManagedAgentConversationListQuery) ([]ManagedAgentConversationDescriptor, error)` (`pkg/pluginsdk/exact.go:298`) | `host.v2.read:managed_agent_conversations` (`internal/plugins/host_exact.go:107`) |
| `SetPaused(ctx context.Context, input ManagedAgentConversationPause) (*CommandResult, ManagedAgentConversationDescriptor, error)` (`pkg/pluginsdk/exact.go:299`) | `host.v2.write:managed_agent_conversations` (`internal/plugins/host_exact.go:108`) |
| `Delete(ctx context.Context, input ManagedAgentConversationDelete) (*CommandResult, error)` (`pkg/pluginsdk/exact.go:300`) | `host.v2.write:managed_agent_conversations` (`internal/plugins/host_exact.go:109`) |
| `EnqueueInput(ctx context.Context, input ManagedAgentInputEnqueue) (*CommandResult, ManagedAgentInputReceipt, error)` (`pkg/pluginsdk/exact.go:301`) | `host.v2.write:managed_agent_conversations` (`internal/plugins/host_exact.go:110`) |
| `GetInput(ctx context.Context, query ManagedAgentInputQuery) (ManagedAgentInputReceipt, error)` (`pkg/pluginsdk/exact.go:302`) | `host.v2.read:managed_agent_conversations` (`internal/plugins/host_exact.go:111`) |
| `ListInputs(ctx context.Context, query ManagedAgentInputListQuery) (ManagedAgentInputPage, error)` (`pkg/pluginsdk/exact.go:303`) | `host.v2.read:managed_agent_conversations` (`internal/plugins/host_exact.go:112`) |
| `CancelInput(ctx context.Context, input ManagedAgentInputCancel) (*CommandResult, ManagedAgentInputReceipt, error)` (`pkg/pluginsdk/exact.go:304`) | `host.v2.write:managed_agent_conversations` (`internal/plugins/host_exact.go:113`) |
| `Dispatch(ctx context.Context, input ManagedAgentConversationDispatch) (*CommandResult, ManagedAgentDispatchStatus, ManagedAgentConversationDescriptor, error)` (`pkg/pluginsdk/exact.go:305`) | `host.v2.write:managed_agent_conversations` (`internal/plugins/host_exact.go:114`) |

#### Lectures Exact

| Signature Go | Capability et preuve |
| --- | --- |
| `ListWorkspaces(context.Context, ExactWorkspaceQuery) (ExactWorkspacePage, error)` (`pkg/pluginsdk/exact_queries.go:310`) | `host.v2.read:workspaces` (`internal/plugins/host_exact_queries.go:46`) |
| `ListWorkflows(context.Context, ExactWorkflowQuery) (ExactWorkflowPage, error)` (`pkg/pluginsdk/exact_queries.go:311`) | `host.v2.read:workflows` (`internal/plugins/host_exact_queries.go:47`) |
| `ListWorkflowSteps(context.Context, ExactWorkflowStepQuery) (ExactWorkflowStepPage, error)` (`pkg/pluginsdk/exact_queries.go:312`) | `host.v2.read:workflows` (`internal/plugins/host_exact_queries.go:48`) |
| `ListTasks(context.Context, ExactTaskQuery) (ExactTaskPage, error)` (`pkg/pluginsdk/exact_queries.go:313`) | `host.v2.read:tasks` (`internal/plugins/host_exact_queries.go:49`) |
| `GetTask(context.Context, ExactTaskGetQuery) (ExactTaskObservation, HostReadReceipt, error)` (`pkg/pluginsdk/exact_queries.go:314`) | `host.v2.read:tasks` (`internal/plugins/host_exact_queries.go:50`) |
| `ListSessions(context.Context, ExactSessionQuery) (ExactSessionPage, error)` (`pkg/pluginsdk/exact_queries.go:315`) | `host.v2.read:sessions` (`internal/plugins/host_exact_queries.go:51`) |
| `ListPendingInteractions(context.Context, ExactInteractionQuery) (ExactInteractionPage, error)` (`pkg/pluginsdk/exact_queries.go:316`) | `host.v2.read:interactions` (`internal/plugins/host_exact_queries.go:52`) |
| `GetInteraction(context.Context, ExactInteractionGetQuery) (ExactInteractionObservation, HostReadReceipt, error)` (`pkg/pluginsdk/exact_queries.go:317`) | `host.v2.read:interactions` (`internal/plugins/host_exact_queries.go:53`) |
| `ListSanitizedMessages(context.Context, ExactMessageQuery) (ExactMessagePage, error)` (`pkg/pluginsdk/exact_queries.go:318`) | `host.v2.read:messages` (`internal/plugins/host_exact_queries.go:54`) |
| `ListTaskInbox(context.Context, ExactTaskInboxQuery) (ExactTaskInboxPage, error)` (`pkg/pluginsdk/exact_queries.go:319`) | `host.v2.read:task_inbox` (`internal/plugins/host_exact_queries.go:55`) |
| `GetTaskDirective(context.Context, ExactTaskDirectiveGetQuery) (TaskDirective, HostReadReceipt, error)` (`pkg/pluginsdk/exact_queries.go:320`) | `host.v2.read:task_directives` (`internal/plugins/host_exact_queries.go:56`) |
| `ListTaskDirectives(context.Context, ExactTaskDirectiveQuery) (ExactTaskDirectivesPage, error)` (`pkg/pluginsdk/exact_queries.go:321`) | `host.v2.read:task_directives` (`internal/plugins/host_exact_queries.go:57`) |
| `GetTaskRelations(context.Context, ExactTaskRelationsQuery) (ExactTaskRelationsPage, error)` (`pkg/pluginsdk/exact_queries.go:322`) | `host.v2.read:task_relations` (`internal/plugins/host_exact_queries.go:58`) |
| `ListTaskRelations(context.Context, ExactTaskRelationsQuery) (ExactTaskRelationsPage, error)` (`pkg/pluginsdk/exact_queries.go:323`) | `host.v2.read:task_relations` (`internal/plugins/host_exact_queries.go:59`) |
| `ListPendingTaskTransitions(context.Context, ExactPendingTaskTransitionsQuery) (ExactPendingTransitionsPage, error)` (`pkg/pluginsdk/exact_queries.go:324`) | `host.v2.read:task_transitions` (`internal/plugins/host_exact_queries.go:60`) |
| `ListChangeRequestEvidence(context.Context, ExactChangeRequestEvidenceQuery) (ExactChangeRequestEvidencePage, error)` (`pkg/pluginsdk/exact_queries.go:325`) | `host.v2.read:change_requests` (`internal/plugins/host_exact_queries.go:61`) |
| `ListTaskUsage(context.Context, ExactTaskUsageQuery) (ExactTaskUsagePage, error)` (`pkg/pluginsdk/exact_queries.go:326`) | `host.v2.read:usage` (`internal/plugins/host_exact_queries.go:62`) |

#### Exécution et interactions Exact

| Signature Go | Capability et preuve |
| --- | --- |
| `EnsureTaskRun(context.Context, ExactTaskRunCommand) (*CommandResult, ExactTaskRunResult, error)` (`pkg/pluginsdk/exact_execution.go:94`) | `host.v2.write:execution` (`internal/plugins/host_exact.go:93`) |
| `StopTaskRun(context.Context, ExactTaskExecutionCommand) (*CommandResult, bool, error)` (`pkg/pluginsdk/exact_execution.go:95`) | `host.v2.write:execution` (`internal/plugins/host_exact.go:94`) |
| `RecoverSession(context.Context, ExactSessionRecoveryCommand) (*CommandResult, ExactTaskRunResult, error)` (`pkg/pluginsdk/exact_execution.go:96`) | `host.v2.write:execution` (`internal/plugins/host_exact.go:95`) |
| `CancelPendingTaskTransition(context.Context, ExactPendingTransitionCommand) (*CommandResult, error)` (`pkg/pluginsdk/exact_execution.go:97`) | `host.v2.write:execution` (`internal/plugins/host_exact.go:96`) |
| `GetSessionModeContext(context.Context, ExactTaskExecutionCommand) (SessionModeContext, error)` (`pkg/pluginsdk/exact_execution.go:98`) | `host.v2.read:sessions` (`internal/plugins/host_exact.go:97`) |
| `SetSessionMode(context.Context, ExactSessionModeCommand) (*CommandResult, string, error)` (`pkg/pluginsdk/exact_execution.go:99`) | `host.v2.write:execution` (`internal/plugins/host_exact.go:98`) |
| `RespondPermission(context.Context, ExactPermissionResponse) (*CommandResult, *Interaction, error)` (`pkg/pluginsdk/exact_execution.go:104`) | `host.v2.write:interactions` (`internal/plugins/host_exact.go:99`) et reçu humain |
| `AnswerClarification(context.Context, ExactClarificationResponse) (*CommandResult, *Interaction, error)` (`pkg/pluginsdk/exact_execution.go:105`) | `host.v2.write:interactions` (`internal/plugins/host_exact.go:100`) et reçu humain |

#### Commandes Exact sur les tâches

| Signature Go | Capability et preuve |
| --- | --- |
| `CreateTask(ctx context.Context, input ExactTaskCreate) (*CommandResult, *Task, error)` (`pkg/pluginsdk/exact_tasks.go:302`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:71`) |
| `SetLabels(ctx context.Context, input ExactTaskLabels) (*CommandResult, *Task, error)` (`pkg/pluginsdk/exact_tasks.go:303`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:72`) |
| `Assign(ctx context.Context, input ExactTaskAssignment) (*CommandResult, *Task, error)` (`pkg/pluginsdk/exact_tasks.go:304`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:73`) |
| `Move(ctx context.Context, input ExactTaskMove) (*CommandResult, *Task, error)` (`pkg/pluginsdk/exact_tasks.go:305`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:74`) |
| `Archive(ctx context.Context, input ExactTaskArchive) (*CommandResult, *Task, error)` (`pkg/pluginsdk/exact_tasks.go:306`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:75`) |
| `AddRelation(ctx context.Context, input ExactTaskRelation) (*CommandResult, error)` (`pkg/pluginsdk/exact_tasks.go:307`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:90`) |
| `RemoveRelation(ctx context.Context, input ExactTaskRelation) (*CommandResult, error)` (`pkg/pluginsdk/exact_tasks.go:308`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:91`) |
| `SendMessage(ctx context.Context, input ExactTaskMessage) (*CommandResult, error)` (`pkg/pluginsdk/exact_tasks.go:309`) | `host.v2.write:messages` (`internal/plugins/host_exact.go:92`) |
| `IssueDirective(ctx context.Context, input ExactTaskDirectiveIssue) (*CommandResult, TaskDirective, error)` (`pkg/pluginsdk/exact_tasks.go:310`) | `host.v2.write:task_directives` (`internal/plugins/host_exact_task_directives.go:25`) |
| `ResolveDirective(ctx context.Context, input ExactTaskDirectiveResolve) (*CommandResult, TaskDirective, error)` (`pkg/pluginsdk/exact_tasks.go:311`) | `host.v2.write:task_directives` (`internal/plugins/host_exact_task_directives.go:25`) |
| `Acquire(ctx context.Context, input ExactTaskManagementClaimAcquire) (*CommandResult, *TaskManagementClaim, error)` (`pkg/pluginsdk/exact_tasks.go:235`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:76`) |
| `Release(ctx context.Context, input ExactTaskManagementClaimRelease) (*CommandResult, *TaskManagementClaim, error)` (`pkg/pluginsdk/exact_tasks.go:236`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:77`) |
| `Transfer(ctx context.Context, input ExactTaskManagementClaimTransfer) (*CommandResult, *TaskManagementClaim, error)` (`pkg/pluginsdk/exact_tasks.go:237`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:78`) |
| `SetCriteria(ctx context.Context, input ExactTaskCompletionCriteria) (*CommandResult, *TaskCompletionGate, error)` (`pkg/pluginsdk/exact_tasks.go:245`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:79`) |
| `Verify(ctx context.Context, input ExactTaskCompletionEvidence) (*CommandResult, *TaskCompletionGate, error)` (`pkg/pluginsdk/exact_tasks.go:246`) | `host.v2.write:tasks` (`internal/plugins/host_exact.go:80`) |

#### Administration et écritures vers les sources

| Signature Go | Capability et preuve |
| --- | --- |
| `Apply(ctx context.Context, command WorkspaceAdminCommand) (*CommandResult, error)` (`pkg/pluginsdk/exact_workspace_admin.go:153`) | `host.v2.write:workspaces` pour les valeurs par défaut, `host.v2.write:workflows` pour les workflows et colonnes, `host.v2.write:repositories` pour les dépôts (`internal/plugins/host_exact_workspace.go:21`, `internal/plugins/host_exact_workspace.go:185–202`) |
| `GetCapabilities(ctx context.Context, query SourceIssueCapabilitiesQuery) (*CommandResult, *SourceIssueCapabilities, *HostReadReceipt, error)` (`pkg/pluginsdk/exact_source_writeback.go:69`) | `host.v2.read:source_issues` (`internal/plugins/host_exact_queries.go:63`) |
| `Comment(ctx context.Context, command SourceIssueWritebackCommand) (*CommandResult, *SourceIssueWritebackReceipt, error)` (`pkg/pluginsdk/exact_source_writeback.go:70`) | `host.v2.write:source_issues` (`internal/plugins/host_exact.go:103`) |
| `Transition(ctx context.Context, command SourceIssueWritebackCommand) (*CommandResult, *SourceIssueWritebackReceipt, error)` (`pkg/pluginsdk/exact_source_writeback.go:71`) | `host.v2.write:source_issues` (`internal/plugins/host_exact.go:104`) |

#### Planification de conversations gérées

| Signature Go | Capability et preuve |
| --- | --- |
| `List(context.Context, ManagedConversationScheduleQuery) ([]ManagedConversationSchedule, error)` (`pkg/pluginsdk/managed_automation_schedules.go:78`) | `host.v2.read:automations` (`internal/plugins/host_exact.go:115`) |
| `Create(context.Context, ManagedConversationScheduleCreate) (*CommandResult, ManagedConversationSchedule, error)` (`pkg/pluginsdk/managed_automation_schedules.go:79`) | `host.v2.write:automations` (`internal/plugins/host_exact.go:116`) |
| `Update(context.Context, ManagedConversationScheduleUpdate) (*CommandResult, ManagedConversationSchedule, error)` (`pkg/pluginsdk/managed_automation_schedules.go:80`) | `host.v2.write:automations` (`internal/plugins/host_exact.go:117`) |
| `SetEnabled(context.Context, ManagedConversationScheduleEnabled) (*CommandResult, ManagedConversationSchedule, error)` (`pkg/pluginsdk/managed_automation_schedules.go:81`) | `host.v2.write:automations` (`internal/plugins/host_exact.go:118`) |
| `Delete(context.Context, ManagedConversationScheduleDelete) (*CommandResult, error)` (`pkg/pluginsdk/managed_automation_schedules.go:82`) | `host.v2.write:automations` (`internal/plugins/host_exact.go:119`) |

#### Fournisseurs d’exécuteurs et d’automatisation

| Signature Go | Capability et preuve |
| --- | --- |
| `CheckpointExecutorResource(context.Context, *CheckpointExecutorResourceRequest) (*CheckpointExecutorResourceResponse, error)` (`pkg/pluginsdk/executor_provider.go:69`) | Contexte et bail de l’opération fournisseur contrôlés (`internal/plugins/executor_provider_host.go:91–108`) |
| `ReportExecutorProgress(context.Context, *ReportExecutorProgressRequest) (*ReportExecutorProgressResponse, error)` (`pkg/pluginsdk/executor_provider.go:70`) | Contexte et bail de l’opération fournisseur contrôlés (`internal/plugins/executor_provider_host.go:91–108`) |
| `ReadExecutorRuntimeArtifact(context.Context, *ReadExecutorRuntimeArtifactRequest, func(*ExecutorRuntimeArtifactChunk) error) error` (`pkg/pluginsdk/executor_provider.go:71`) | Contexte et bail de l’opération fournisseur contrôlés (`internal/plugins/executor_provider_host.go:91–108`) |
| `ValidateExecutorProfile(context.Context, *ValidateExecutorProfileRequest) (*ValidateExecutorProfileResponse, error)` (`pkg/pluginsdk/executor_provider.go:51`) | `executor_provider` (`internal/plugins/manifest/executor_provider.go:34–44`), interface de rappel côté plugin |
| `ProvisionExecutorEnvironment(context.Context, *ProvisionExecutorEnvironmentRequest) (*ProvisionExecutorEnvironmentResponse, error)` (`pkg/pluginsdk/executor_provider.go:52`) | `executor_provider` (`internal/plugins/manifest/executor_provider.go:34–44`), interface de rappel côté plugin |
| `RecoverExecutorOperation(context.Context, *RecoverExecutorOperationRequest) (*RecoverExecutorOperationResponse, error)` (`pkg/pluginsdk/executor_provider.go:53`) | `executor_provider` (`internal/plugins/manifest/executor_provider.go:34–44`), interface de rappel côté plugin |
| `AttachExecutorEnvironment(context.Context, *AttachExecutorEnvironmentRequest) (*AttachExecutorEnvironmentResponse, error)` (`pkg/pluginsdk/executor_provider.go:54`) | `executor_provider` (`internal/plugins/manifest/executor_provider.go:34–44`), interface de rappel côté plugin |
| `InspectExecutorEnvironment(context.Context, *InspectExecutorEnvironmentRequest) (*InspectExecutorEnvironmentResponse, error)` (`pkg/pluginsdk/executor_provider.go:55`) | `executor_provider` (`internal/plugins/manifest/executor_provider.go:34–44`), interface de rappel côté plugin |
| `ResolveExecutorConnection(context.Context, *ResolveExecutorConnectionRequest) (*ResolveExecutorConnectionResponse, error)` (`pkg/pluginsdk/executor_provider.go:56`) | `executor_provider` (`internal/plugins/manifest/executor_provider.go:34–44`), interface de rappel côté plugin |
| `DestroyExecutorEnvironment(context.Context, *DestroyExecutorEnvironmentRequest) (*DestroyExecutorEnvironmentResponse, error)` (`pkg/pluginsdk/executor_provider.go:57`) | `executor_provider` (`internal/plugins/manifest/executor_provider.go:34–44`), interface de rappel côté plugin |
| `DescribeAutomationCondition(context.Context, *AutomationConditionRequest) (*AutomationConditionResponse, error)` (`pkg/pluginsdk/automation.go:13`) | Déclaration `automation_conditions` et condition publique (`internal/plugins/manifest/manifest.go:57`, `internal/plugins/automation.go:23–32`). Capability dédiée non documentée dans le SDK. |
| `VerifyAutomationWebhook(context.Context, *AutomationWebhookRequest) (*AutomationWebhookResponse, error)` (`pkg/pluginsdk/automation.go:14`) | Déclaration `automation_conditions` et condition publique (`internal/plugins/manifest/manifest.go:57`, `internal/plugins/automation.go:23–32`). Capability dédiée non documentée dans le SDK. |

`ExecutorProvider() ExecutorProviderHostAPI` est l’accesseur côté hôte. Les rappels `ExecutorProviderPlugin` et `AutomationAdapter` sont implémentés par le plugin fournisseur. (`pkg/pluginsdk/executor_provider.go:50–71`, `pkg/pluginsdk/automation.go:10–15`)

## Appels observés dans le plugin

| Appel | Déclaration correspondante dans le manifeste | Sites d'appel hors tests |
| --- | --- | --- |
| `GetConfig` | Aucune capability (`pkg/pluginsdk/host.go:54`). | `server/plugin.go:149`, `server/webhooks.go:44` |
| `GetState` | `state` (`manifest.yaml:32`) | `server/state.go:32`, `server/notify.go:135` |
| `SetState` | `state` (`manifest.yaml:32`) | `server/state.go:40`, `server/notify.go:144`, `server/notify.go:158` |
| `InvokeUtilityAgent` | `agent_invoke` (`manifest.yaml:33`) | `server/triage.go:350`, `server/triage.go:356`, `server/triage.go:364` |
| `Repositories().List` | `api_read: repositories` (`manifest.yaml:34`) | `server/triage.go:117` |
| `Tasks().Create` | `api_write: tasks` (`manifest.yaml:35`) | `server/triage.go:269` |
| `Tasks().Get` | `api_read: tasks` (`manifest.yaml:34`) | `server/actions.go:56`, `server/actions.go:401`, `server/alerts.go:299`, `server/filter.go:111`, `server/inflight.go:82`, `server/moves.go:115`, `server/notify.go:188` |
| `Tasks().List` | `api_read: tasks` (`manifest.yaml:34`) | `server/actions.go:193`, `server/status.go:31` |
| `Tasks().Move` | `api_write: tasks` (`manifest.yaml:35`) | `server/actions.go:98`, `server/triage.go:303` |
| `Workflows().List` | `api_read: workflows` (`manifest.yaml:34`) | `server/actions.go:274`, `server/filter.go:164`, `server/triage.go:93` |
| `Workflows().ListSteps` | `api_read: workflows` (`manifest.yaml:34`) | `server/actions.go:83`, `server/actions.go:281`, `server/moves.go:158`, `server/triage.go:105` |
| `Workspaces().List` | `api_read: workspaces` (`manifest.yaml:34`) | `server/filter.go:159`, `server/triage.go:78` |
| `pluginsdk.Interactions(host)`, puis `ListPending` | `api_read: interactions` (`manifest.yaml:34`) | `server/status.go:77`, `server/status.go:78`, `server/alerts.go:276`, `server/alerts.go:280` |

## Interactions

Le plugin demande l’accesseur `pluginsdk.Interactions` et lit `ListPending` par pages dans `/status` et dans le traitement des alertes. `ListPending` et `Get` requièrent `api_read:interactions`. Les variantes Exact de lecture utilisent `host.v2.read:interactions` et renvoient des observations. (`server/status.go:44`, `server/status.go:77`, `server/alerts.go:258`, `server/alerts.go:276`, `pkg/pluginsdk/interactions.go:129–142`, `pkg/pluginsdk/exact_queries.go:316–317`, `internal/plugins/host_exact_queries.go:52–53`)

Les méthodes historiques de réponse et d’annulation restent exposées pour la compatibilité des sources. L’hôte épinglé les refuse avec `PermissionDenied` car elles ne transportent ni la version de ressource observée ni un reçu de réponse humaine. (`pkg/pluginsdk/interactions.go:129–157`, `internal/plugins/host_interactions.go:136–155`)

L’accesseur `HostExactInteractionCommands` expose `RespondPermission(context.Context, ExactPermissionResponse) (*CommandResult, *Interaction, error)` et `AnswerClarification(context.Context, ExactClarificationResponse) (*CommandResult, *Interaction, error)`, mappés vers les RPC `RespondPermissionExact` et `AnswerClarificationExact`. Le droit `host.v2.write:interactions` et un `HumanResponseReceiptID string` sont exigés. La requête transporte aussi la version observée, la révision d’approbation et le digest du manifeste. L’hôte contrôle la présence du reçu, puis consomme le reçu natif lié à l’espace, à l’interaction, à sa version et à la réponse. Le point d’émission contrôle l’identité de l’utilisateur et son droit de contrôle de session. (`pkg/pluginsdk/exact_execution.go:74–105`, `pkg/pluginsdk/exact_execution.go:126`, `pkg/pluginsdk/exact_execution_grpc.go:210–227`, `internal/plugins/host_exact.go:99–100`, `internal/plugins/host_exact_interactions.go:18`, `internal/plugins/host_exact_interactions.go:43`, `internal/plugins/host_exact_interactions.go:64`, `internal/plugins/host_exact_interactions.go:92`, `internal/plugins/host_exact_interactions.go:151–155`, `internal/plugins/human_interaction_receipt_handlers.go:38–86`)

`HostReadReceipt` atteste une lecture avec notamment l’installation, l’espace, la révision de capacité et la version du snapshot. Ce reçu de lecture ne donne aucun droit de réponse. Le manifeste Telegram accorde la lecture des interactions. Le mainteneur réserve la résolution officielle à Kandev. Les échanges TG-V2b restent consultatifs. (`pkg/pluginsdk/exact_queries.go:19–22`, `pkg/pluginsdk/exact_queries.go:368–372`, `manifest.yaml:34–35`)

## Données de tâche et réveil

| Sujet | Disponibilité sur le SDK épinglé |
| --- | --- |
| Plans et feuilles de route de tâche | **Non disponible** dans le contrat Host du SDK `2d93502c`. Les recherches `GetTaskPlan`, `TaskPlan` et `Roadmap` dans le SDK et les fichiers protobuf ne renvoient aucune opération. `PlanMode` configure le lancement de l’agent. (`pkg/pluginsdk/host.go:129–158`, `pkg/pluginsdk/exact_queries.go:309–327`, `pkg/pluginsdk/exact_tasks.go:301–312`, `pkg/pluginsdk/data_types.go:1267–1278`, `proto/kandev/plugin/v1/plugin.proto:66–254`) |
| Relations parent/enfant | **Disponible** en lecture avec `Task.ParentID` et `Tasks().List` filtré par `TaskFilter.ParentID` sous `api_read:tasks`. `CreateTaskInput.ParentID` fixe le parent à la création sous `api_write:tasks`. Les relations Exact d’ajout/retrait correspondent aux dépendances de tâche. La réaffectation d’un parent existant est **non disponible** dans les écritures examinées (motifs `ParentID`, `ParentId`, `AddRelation`, `UpdateTaskInput`). (`pkg/pluginsdk/data_types.go:110`, `pkg/pluginsdk/data_types.go:428`, `pkg/pluginsdk/data_types.go:1129`, `pkg/pluginsdk/data_types.go:1298`, `pkg/pluginsdk/host.go:130–157`, `internal/plugins/host_write.go:350`, `internal/plugins/host_exact.go:90–91`) |
| Message vers une session | **Disponible** via `Messages().Send(ctx, taskID, sessionID, text)` avec `api_write:messages`, ajouté au manifeste en 0.5.0. La session primaire est ciblée si `sessionID` est vide et le retour indique `queued`, `sent` ou `started`. L’écriture Exact `TaskCommands().SendMessage` requiert `host.v2.write:messages` et une version de ressource attendue. Le manifeste Telegram accorde uniquement `api_write: messages` pour ce scénario. (`pkg/pluginsdk/host.go:220–235`, `internal/plugins/host_write.go:756–759`, `pkg/pluginsdk/exact_tasks.go:101–115`, `internal/plugins/host_exact.go:92`) |
| Événements | Le manifeste abonne le plugin à `task.state_changed`, `task.created`, `task.updated`, `task.moved` et `session.pending_action_changed`. Le SDK livre à `Plugin.OnEvent` un type générique `Event` avec `EventID`, `EventType`, `OccurredAt`, `WorkspaceID` et `Payload`. Les cinq noms sont définis côté hôte. Le plugin peut réveiller sa boucle locale d’alertes via `nudge()`. (`manifest.yaml:31`, `pkg/pluginsdk/types.go:22–30`, `pkg/pluginsdk/plugin.go:18`, `internal/events/types.go:9–13`, `internal/events/types.go:110–113`, `server/plugin.go:90`, `server/plugin.go:99`, `server/plugin.go:107`, `server/alerts.go:53`, `server/alerts.go:64`) |
| Automatisations et réveil TG-V2c | `AutomationAdapter` décrit et vérifie des conditions fournies par un plugin. Les planifications gérées sont liées à une conversation du plugin avec ses déclencheurs, sous `host.v2.read:automations` ou `host.v2.write:automations`. `EnsureTaskRun` ouvre un chemin natif de lancement d’une tâche sous `host.v2.write:execution`. Une capacité de réveil natif du pilote sur la seule base des droits du manifeste et d’un événement Telegram est **non disponible** dans ce contrat (motifs `Wake`, `Resume`, `EnsureTaskRun`, `ManagedConversationSchedule`, `AutomationAdapter`). Retenir le réveil manuel pour TG-V2c tant que l’admission, le droit nécessaire et le chemin de réveil choisi n’ont pas été établis sur une instance de test. (`pkg/pluginsdk/automation.go:10–15`, `pkg/pluginsdk/managed_automation_schedules.go:12–29`, `pkg/pluginsdk/managed_automation_schedules.go:77–86`, `pkg/pluginsdk/exact_execution.go:93–99`, `internal/plugins/host_exact.go:93–98`, `internal/plugins/host_exact.go:115–119`, `manifest.yaml:31–35`) |
| Métadonnées workflow, colonne, état et dates | `Task` expose `WorkspaceID`, `WorkflowID`, `State`, `WorkflowStepID`, `Position`, `CreatedAt`, `UpdatedAt`, ainsi que `StartedAt`, `CompletedAt`, `ArchivedAt` et `QueuedAt` optionnels. `WorkflowStep` expose notamment `ID`, `WorkflowID`, `Name`, `Position`, `StageType`, `Color` et les types d’actions d’entrée. `/task` résout les noms de workflow et de colonne, affiche l’état et met à l’heure UTC la date lisible. `/status` utilise `Task.UpdatedAt` et `Interaction.CreatedAt`; le code de déplacement utilise `WorkflowStep.Position`. (`pkg/pluginsdk/data_types.go:95–110`, `pkg/pluginsdk/data_types.go:115–133`, `pkg/pluginsdk/data_types.go:587–605`, `server/actions.go:87`, `server/actions.go:246`, `server/actions.go:255`, `server/actions.go:258`, `server/actions.go:270`, `server/actions.go:281`, `server/status.go:40`, `server/status.go:50`) |

### Contrat de réveil TG-REPRISE (0.5.0)

Le plugin exige un `SessionID` explicite. L’hôte refuse une session inconnue ou étrangère à la tâche avant mise en file. Le statut `queued` désigne une mise en file pour la session en cours. Les statuts `sent` et `started` désignent respectivement une sollicitation de la session existante ou le lancement de cette même session si elle attend son premier tour. Le plugin vérifie que l’identifiant retourné correspond à celui de la demande d’avis. (`pkg/pluginsdk/data_types.go:1418–1426`, `internal/backendapp/adapters_plugin_messenger.go:110–121`, `:134–167`, `:178–190`, `:216–229`)

Le chemin d’envoi de l’hôte refuse une tâche archivée. Le plugin contrôle aussi `WorkspaceID`, `ArchivedAt` et `State` via `Tasks().Get` immédiatement avant l’appel. Il écarte les tâches terminées, annulées ou en échec. La lecture et l’envoi sont deux appels distincts. L’API utilisée ne permet pas de conditionner l’envoi à la version de tâche observée par le plugin. (`internal/plugins/host_data.go:471–485`, `internal/plugins/host_data_mappers.go:95–137`, `pkg/pluginsdk/host.go:229–235`)

La réponse et la réservation du réveil sont persistées ensemble avant tout envoi. Une erreur peut survenir après la mise en file. Le plugin n’effectue aucune relance automatique et traite une réservation restée sans résultat comme incertaine au redémarrage. Le rappel contient uniquement le texte fixe et l’identifiant de l’avis généré par le plugin. (`server/feedback_telegram.go`, `server/feedback_wake.go`)

Le SDK épinglé permet la compilation et les tests automatisés du contrat. La CI `base-floor` vérifie la version minimale déclarée. La recette TG-REPRISE sur Kandev TEST vérifie l’admission de la nouvelle capacité et la reprise de la session avant le passage en production. [Recette TG-REPRISE](SMOKE.md#réveil-tg-reprise)

## Limites Telegram et reprise du poller

- **Callbacks, 64 octets.** Le code construit `m:<taskID>` et `d:<taskID>`. Avec l'UUID de 36 octets prévu par le commentaire, la chaîne fait 38 octets. La construction du bouton et la sérialisation transmettent la valeur sans contrôle explicite de longueur. (`server/actions.go:15`, `server/actions.go:31`, `server/telegram.go:204`)
- **Texte, 4 096 caractères.** `capMessage` tronque à 4 096 points de code avec une ellipse, par exemple dans la fiche `/task` et dans `notify_user`. Le client envoie le champ `text` en une requête sans découpage. `notify_user` valide le texte d'entrée à 3 500 points de code avant d'ajouter la ligne de tâche. (`server/format.go:14`, `server/format.go:171`, `server/format.go:180`, `server/actions.go:266`, `server/telegram.go:187`, `server/notify.go:22`, `server/notify.go:81`, `server/notify.go:192`)
- **Réponse 429.** Pour un `retry_after` positif, le client enregistre une attente partagée plafonnée à cinq minutes. Il retente l'appel une fois et actualise l'attente commune si le second résultat est aussi un 429 avec délai positif. (`server/telegram.go:22`, `server/telegram.go:239`, `server/telegram.go:259`, `server/telegram.go:277`, `server/telegram.go:295`, `server/telegram.go:338`)
- **Offset durable.** Le poller relit `telegram_offset` dans l'état d'instance au démarrage et réessaie si la lecture échoue. Il demande les mises à jour à cet offset et persiste `UpdateID + 1` avant de traiter chaque mise à jour. Si l'écriture échoue, il rend le dernier offset accepté sans traiter l'élément courant. (`server/state.go:13`, `server/state.go:32`, `server/state.go:40`, `server/state.go:47`, `server/state.go:56`, `server/poller.go:75`, `server/poller.go:99`)
- **Fenêtre de perte.** Un arrêt après la persistance de l'offset peut perdre une commande, sa réponse ou une partie de son traitement. La prochaine lecture reprend à l'offset avancé. Le plugin tente d'enregistrer séparément les commandes `/status` et `/new` en cours afin d'avertir au redémarrage. Cette trace est facultative et l'identifiant de tâche est enregistré après la création. Si le processus s'arrête entre la création et cet enregistrement, l'avis peut inviter à répéter `/new` alors qu'une tâche existe déjà. (`server/poller.go:109`, `server/poller.go:137`, `server/inflight.go:22`, `server/inflight.go:40`, `server/inflight.go:68`, `server/inflight.go:78`, `server/bot.go:66`, `server/triage.go:269`, `server/triage.go:280`)
- **Filtrage.** Le chemin des messages exige un chat privé et un expéditeur autorisé. Les callbacks suivent une branche distincte qui contrôle la liste des expéditeurs autorisés. (`server/poller.go:120`, `server/actions.go:41`)

## Écritures de tâches à retirer dans TG-V2a

- Le bouton `Done` émet un callback `d:`. `markDone` trie les colonnes par position, sélectionne la première dont le nom désigne une fin, dont `Done`, et prend la dernière colonne par défaut. Il déplace la tâche vers cette colonne, ce qui peut court-circuiter les étapes de validation humaine ou déplacer la tâche dans une colonne qui ne clôture pas le travail. (`server/actions.go:31`, `server/actions.go:72`, `server/actions.go:82`, `server/actions.go:98`, `server/triage.go:66`)
- `/new` appelle le triage et `Tasks().Create`. Si la création renvoie une tâche terminée dans une colonne différente de celle de départ et que la colonne de départ est connue, le plugin essaie de la rouvrir par `Tasks().Move`. Les appels `InvokeUtilityAgent` observés sont tous dans le triage de `/new`. TG-V2a doit retirer `api_write: tasks` et vérifier si `agent_invoke` est encore nécessaire après le retrait de cette commande. (`server/poller.go:142`, `server/triage.go:256`, `server/triage.go:269`, `server/triage.go:298`, `server/triage.go:322`, `server/triage.go:348`, `manifest.yaml:33`, `manifest.yaml:35`)

## Idempotence de `notify_user`

L'identité combine le workspace, le destinataire et `idempotency_key`. Le destinataire est l'utilisateur ciblé ou `all` pour l'ensemble autorisé. Le plugin lit l'état, réserve la clé avant l'envoi puis consigne le résultat. Une répétition avec un texte différent crée un conflit de clé. Avec le même texte, le plugin renvoie le résultat enregistré ou marque la tentative précédente comme incertaine en l'absence de résultat. (`server/notify.go:89`, `server/notify.go:133`, `server/notify.go:143`, `server/notify.go:158`, `server/notify.go:166`, `server/notify.go:238`)

Une erreur de transport peut masquer un envoi accepté. Après une erreur d'enregistrement du résultat, le plugin signale `receipt_not_saved` et la réservation bloque une répétition. Conserver cette sémantique et éviter toute relance avec une nouvelle clé tant qu'une vérification humaine de l'envoi reste nécessaire. (`server/notify.go:154`, `server/notify.go:178`, `server/notify.go:196`, `server/notify.go:214`, `manifest.yaml:51`)

## Compatibilité et tests de référence

La déclaration `api_version: 1` et le minimum `0.95.0` sont lisibles dans le fork. La preuve du pilote rapporte une compilation et un empaquetage hors ligne réussis pour le couple de SHA. L'association du SHA SDK à l'étiquette `0.98.0` est **non vérifiée** (aucun tag dans la copie inspectée par le pilote). La présence de la version de Kandev cible de la recette et son interopérabilité gRPC avec ce paquet restent **non vérifiées**. Une compilation locale ne mesure que le couple de sources utilisé. (`manifest.yaml:4`, `manifest.yaml:14`, `.kandev-sdk-ref:1`, `go.mod:35`, `Makefile:84`)

Résultats de référence rapportés par le pilote le 22 décembre 2026 pour `edcb4068d66b430967ba608785d012bd479f6484`, avec le SDK épinglé et le cache Go administré. Les cibles sont définies dans `Makefile:38`, `Makefile:44`, `Makefile:47`, `Makefile:57`, `Makefile:60` et `Makefile:105`, et la commande UI dans `package.json:9`.

| Commande de référence | Résultat consigné par le pilote |
| --- | --- |
| `make check-format` | rc 0 |
| `make vet` | rc 0 |
| `make test-backend` et `go test -v ./server/...` | Succès, 210 PASS, 0 FAIL, 0 SKIP. Résultat confirmé par le reçu Go Backend ci-dessous. |
| `make verify-package-host` | rc 0 |
| `npm run test:ui` | 11 PASS, 0 FAIL |
| `make test-package-verifier` | Tests du vérificateur réussis |
| `make test-release-version` | Tests du contrôle de version réussis |

### Reproduction hors ligne et reçu Go Backend

La procédure d’extraction et les variables de build figurent dans [AGENTS.md](../AGENTS.md#contrôles-hors-ligne). Elle exécute `make check-format`, `make vet`, `make test-backend`, `make verify-package-host`, `npm run test:ui`, `make test-package-verifier` et `make test-release-version` sur l’archive du SHA contrôlé. (`Makefile:38–61`, `Makefile:84–90`, `Makefile:105–110`, `package.json:9`)

Les exécutions locales de la base les 22 et 23 décembre 2026 ont utilisé Go `go1.27.4-X:nodwarf5 linux/amd64`, Node `v26.13.1` et npm `12.2.3`. Format, vet, empaquetage hôte, suite UI et deux scripts de vérification ont abouti avec rc 0. Le rapport npm de ce profil compte le fichier de test. La commande complémentaire `node --test-isolation=none --test --test-reporter=tap tests/ui-settings.test.js` a confirmé 11 PASS, 0 FAIL, 0 SKIP. (`package.json:9`, `tests/ui-settings.test.js:80`, `tests/ui-settings.test.js:192`)

Le premier essai local du backend après montage du SDK a été interrompu par le refus de socket de boucle locale au démarrage de `TestHTTPTelegram_GetMe`. Le 23 décembre 2026, Dev Tools 0.5 a confirmé via `qa_go_status` la réussite du backend sur la base exacte `edcb4068d66b430967ba608785d012bd479f6484`, avec le SDK épinglé et l’image `sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5`. Le reçu indique rc 0, 210 PASS distincts, 0 FAIL, 0 SKIP. Il comprend `TestHTTPTelegram_GetMe`. (`server/telegram_test.go:36`, `server/telegram_test.go:75`)

- Empreinte du rapport Go Backend, champ `log_sha256` : `43d906012c6d9e645ed04cfdda39660812ea947b780ec83b0c61e93296b9100d`.
- Empreinte des identités PASS, SHA-256 des noms triés, un par ligne, retour à la ligne final : `cbc94b180f52da5001329447f59e344db56f52af2448c6ede89080aff9502e83`.
