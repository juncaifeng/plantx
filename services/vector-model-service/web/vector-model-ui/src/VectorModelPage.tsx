import React, { useEffect, useState } from 'react';
import {
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  List,
  Modal,
  Space,
  Tag,
  Typography,
  message,
  Popconfirm,
  Select,
  Divider,
} from 'antd';
import {
  RobotOutlined,
  PlusOutlined,
  DeleteOutlined,
  ExperimentOutlined,
} from '@ant-design/icons';
import { useKitContext } from '@plantx/kit-sdk-kit';
import {
  createVectorModelClient,
  VectorModelClient,
  type VectorModel,
  type CreateModelRequest,
  type ProviderType,
} from '@plantx/vector-model-sdk-api';

const { Title, Paragraph, Text } = Typography;
const { TextArea } = Input;

export function VectorModelPage() {
  const { apiClient, permissions = [] } = useKitContext();
  const [client, setClient] = useState<VectorModelClient | null>(null);
  const [models, setModels] = useState<VectorModel[]>([]);
  const [loading, setLoading] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [testOpen, setTestOpen] = useState(false);
  const [testingModel, setTestingModel] = useState<VectorModel | null>(null);
  const [testInputs, setTestInputs] = useState('Hello, world!\n你好世界');
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<string>('');
  const [form] = Form.useForm();

  useEffect(() => {
    if (!apiClient) return;
    setClient(createVectorModelClient({ client: apiClient, basePath: '/api' }));
  }, [apiClient]);

  const canCreate = permissions.includes('vectormodel:create');
  const canDelete = permissions.includes('vectormodel:delete');
  const canEmbed = permissions.includes('vectormodel:embed');

  const list = async () => {
    if (!client) return;
    setLoading(true);
    try {
      const res = await client.listModels({ page_size: 100 });
      setModels(res.models);
    } catch (e: any) {
      message.error(e?.message || 'Failed to load models');
      // eslint-disable-next-line no-console
      console.error('failed to list models', e);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    list();
  }, [client]);

  const handleCreate = async () => {
    if (!client) return;
    try {
      const values = await form.validateFields();
      const req: CreateModelRequest = {
        name: values.name,
        model_id: values.model_id,
        provider_type: values.provider_type,
        endpoint: values.endpoint,
        dimensions: values.dimensions,
        api_key_env: values.api_key_env,
      };
      await client.createModel(req);
      message.success('Model created');
      setCreateOpen(false);
      form.resetFields();
      list();
    } catch (e: any) {
      if (e?.errorFields) return;
      message.error(e?.message || 'Failed to create model');
    }
  };

  const handleDelete = async (id: string) => {
    if (!client) return;
    try {
      await client.deleteModel(id);
      message.success('Model deleted');
      list();
    } catch (e: any) {
      message.error(e?.message || 'Failed to delete model');
    }
  };

  const handleTest = async () => {
    if (!client || !testingModel) return;
    const inputs = testInputs.split('\n').map((s) => s.trim()).filter(Boolean);
    if (inputs.length === 0) {
      message.warning('Please enter at least one input text');
      return;
    }
    setTesting(true);
    setTestResult('');
    try {
      const res = await client.embed({ model_id: testingModel.id, inputs });
      const summary = res.embeddings
        .map(
          (e, i) =>
            `[${i}] dims=${e.dimensions}  first5=[${e.values.slice(0, 5).map((v) => v.toFixed(4)).join(', ')}...]`,
        )
        .join('\n');
      setTestResult(
        `provider_model_id: ${res.provider_model_id}\nmodel_id: ${res.model_id}\ndimensions: ${res.dimensions}\ncount: ${res.embeddings.length}\n\n${summary}`,
      );
    } catch (e: any) {
      setTestResult(`ERROR: ${e?.message || 'Embed failed'}`);
    } finally {
      setTesting(false);
    }
  };

  const openTest = (m: VectorModel) => {
    setTestingModel(m);
    setTestResult('');
    setTestInputs('Hello, world!\n你好世界');
    setTestOpen(true);
  };

  return (
    <Space direction="vertical" size={16} style={{ width: '100%' }}>
      <Card>
        <Space align="center" style={{ width: '100%', justifyContent: 'space-between' }}>
          <Space align="center">
            <RobotOutlined style={{ fontSize: 24, color: '#1677ff' }} />
            <div>
              <Title level={4} style={{ margin: 0 }}>Vector Model Connectors</Title>
              <Paragraph type="secondary" style={{ margin: 0 }}>
                Manage embedding model endpoints and invoke them via unified API
              </Paragraph>
            </div>
          </Space>
          {canCreate && (
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>
              Register Model
            </Button>
          )}
        </Space>
      </Card>

      <Card>
        <List
          loading={loading}
          dataSource={models}
          locale={{ emptyText: 'No models registered yet' }}
          renderItem={(m) => (
            <List.Item
              actions={[
                canEmbed && (
                  <Button
                    key="test"
                    type="link"
                    icon={<ExperimentOutlined />}
                    onClick={() => openTest(m)}
                  >
                    Test Embed
                  </Button>
                ),
                canDelete && (
                  <Popconfirm
                    key="del"
                    title="Delete this model connector?"
                    onConfirm={() => handleDelete(m.id)}
                    okText="Delete"
                    cancelText="Cancel"
                    okButtonProps={{ danger: true }}
                  >
                    <Button type="link" danger icon={<DeleteOutlined />}>
                      Delete
                    </Button>
                  </Popconfirm>
                ),
              ].filter(Boolean)}
            >
              <List.Item.Meta
                title={
                  <Space>
                    <Text strong>{m.name}</Text>
                    <Tag color="blue">{m.model_id}</Tag>
                    <Tag color="green">{m.dimensions}d</Tag>
                    <Tag color="purple">{m.provider_type.replace('PROVIDER_TYPE_', '').toLowerCase()}</Tag>
                  </Space>
                }
                description={
                  <Space direction="vertical" size={2}>
                    <Text type="secondary">{m.endpoint}</Text>
                    <Text type="secondary" style={{ fontSize: 12 }}>ID: {m.id}</Text>
                  </Space>
                }
              />
            </List.Item>
          )}
        />
      </Card>

      <Modal
        title="Register Vector Model Connector"
        open={createOpen}
        onOk={handleCreate}
        onCancel={() => {
          setCreateOpen(false);
          form.resetFields();
        }}
        okText="Create"
        width={560}
        destroyOnClose
      >
        <Form form={form} layout="vertical" preserve={false} initialValues={{ provider_type: 'PROVIDER_TYPE_OPENAI_COMPATIBLE' as ProviderType, dimensions: 1536, endpoint: 'https://api.openai.com' }}>
          <Form.Item name="name" label="Display Name" rules={[{ required: true }]}>
            <Input placeholder="e.g. OpenAI text-embedding-3-small" />
          </Form.Item>
          <Form.Item name="model_id" label="Provider Model ID" rules={[{ required: true }]}>
            <Input placeholder="e.g. text-embedding-3-small" />
          </Form.Item>
          <Form.Item name="provider_type" label="Provider Type" rules={[{ required: true }]}>
            <Select
              options={[
                { value: 'PROVIDER_TYPE_OPENAI_COMPATIBLE', label: 'OpenAI Compatible (/v1/embeddings)' },
              ]}
            />
          </Form.Item>
          <Form.Item name="endpoint" label="API Endpoint Base URL" rules={[{ required: true }]}>
            <Input placeholder="https://api.openai.com" />
          </Form.Item>
          <Form.Item name="api_key_env" label="API Key Env Var" rules={[{ required: true }]}>
            <Input placeholder="e.g. OPENAI_API_KEY (server reads from env)" />
          </Form.Item>
          <Form.Item name="dimensions" label="Vector Dimensions (0 = auto)" rules={[{ required: true }]}>
            <InputNumber min={0} max={32768} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={`Test Embed: ${testingModel?.name ?? ''}`}
        open={testOpen}
        onOk={handleTest}
        onCancel={() => setTestOpen(false)}
        okText="Embed"
        confirmLoading={testing}
        width={640}
      >
        <Form layout="vertical">
          <Form.Item label="Input texts (one per line)">
            <TextArea
              rows={4}
              value={testInputs}
              onChange={(e) => setTestInputs(e.target.value)}
              placeholder="Enter texts to embed"
            />
          </Form.Item>
        </Form>
        <Divider style={{ margin: '8px 0' }} />
        <div>
          <Text strong>Result:</Text>
          <pre
            style={{
              background: '#f5f5f5',
              padding: 12,
              borderRadius: 4,
              maxHeight: 280,
              overflow: 'auto',
              marginTop: 8,
              fontSize: 12,
              whiteSpace: 'pre-wrap',
            }}
          >
            {testResult || '(click Embed to run)'}
          </pre>
        </div>
      </Modal>
    </Space>
  );
}
