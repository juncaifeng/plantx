import React, { useEffect, useMemo, useState } from 'react';
import { Badge, Card, Col, Row, Statistic, Table, Tag, Typography, message } from 'antd';
import {
  ApiOutlined,
  AppstoreOutlined,
  CloudServerOutlined,
  DatabaseOutlined,
  GlobalOutlined,
  MenuOutlined,
  PartitionOutlined,
} from '@ant-design/icons';
import { useKitContext } from '@plantx/kit-sdk-kit';
import { RegistryServiceClient, type GetDashboardResponse, type DashboardServiceStatus } from '@plantx/kit-sdk-api/registry';

const statusColorMap: Record<string, string> = {
  ONLINE: 'green',
  OFFLINE: 'red',
  PENDING: 'orange',
  DRAFT: 'default',
  UPDATING: 'blue',
  UNSPECIFIED: 'default',
};

const statusTextMap: Record<string, string> = {
  ONLINE: '在线',
  OFFLINE: '离线',
  PENDING: '待上线',
  DRAFT: '草稿',
  UPDATING: '更新中',
  UNSPECIFIED: '未知',
};

export function DashboardTab() {
  const { apiClient } = useKitContext();
  const registryClient = useMemo(
    () => (apiClient ? new RegistryServiceClient(apiClient) : null),
    [apiClient],
  );

  const [dashboard, setDashboard] = useState<GetDashboardResponse | null>(null);
  const [loading, setLoading] = useState(false);

  const fetchDashboard = async () => {
    if (!registryClient) return;
    setLoading(true);
    try {
      const res = await registryClient.getDashboard();
      setDashboard(res);
    } catch (e) {
      message.error('加载 Dashboard 失败');
      console.error('failed to fetch dashboard', e);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchDashboard();
    const timer = setInterval(fetchDashboard, 30000);
    return () => clearInterval(timer);
  }, [registryClient]);

  const backstageSummary = dashboard?.backstageSummary;

  const serviceColumns = [
    {
      title: '服务名称',
      dataIndex: 'serviceName',
      key: 'serviceName',
      render: (name: string) => (
        <Typography.Text strong>{name}</Typography.Text>
      ),
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      render: (status: string) => (
        <Badge
          status={statusColorMap[status] as 'success' | 'error' | 'warning' | 'default' | 'processing'}
          text={statusTextMap[status] ?? status}
        />
      ),
    },
    {
      title: 'gRPC 地址',
      dataIndex: 'grpcHost',
      key: 'grpcHost',
      render: (host: string) => (
        <Typography.Text code>{host || '-'}</Typography.Text>
      ),
    },
    {
      title: 'REST 前缀',
      dataIndex: 'restPrefix',
      key: 'restPrefix',
      render: (prefix: string) => (
        <Typography.Text code>{prefix || '-'}</Typography.Text>
      ),
    },
    {
      title: '微前端',
      dataIndex: 'microAppCount',
      key: 'microAppCount',
      render: (count: number) => (
        <Tag color={count > 0 ? 'blue' : 'default'}>{count}</Tag>
      ),
    },
    {
      title: '所属应用',
      dataIndex: 'applicationName',
      key: 'applicationName',
      render: (name: string) => name || '-',
    },
  ];

  return (
    <div>
      <Row gutter={[16, 16]}>
        <Col xs={12} sm={8} md={6} lg={4}>
          <Card>
            <Statistic
              title="服务总数"
              value={dashboard?.totalServices ?? 0}
              prefix={<CloudServerOutlined />}
              loading={loading}
            />
          </Card>
        </Col>
        <Col xs={12} sm={8} md={6} lg={4}>
          <Card>
            <Statistic
              title="在线服务"
              value={dashboard?.onlineServices ?? 0}
              valueStyle={{ color: '#3f8600' }}
              prefix={<CloudServerOutlined />}
              loading={loading}
            />
          </Card>
        </Col>
        <Col xs={12} sm={8} md={6} lg={4}>
          <Card>
            <Statistic
              title="离线服务"
              value={dashboard?.offlineServices ?? 0}
              valueStyle={{ color: '#cf1322' }}
              prefix={<CloudServerOutlined />}
              loading={loading}
            />
          </Card>
        </Col>
        <Col xs={12} sm={8} md={6} lg={4}>
          <Card>
            <Statistic
              title="微前端"
              value={dashboard?.totalMicroApps ?? 0}
              prefix={<AppstoreOutlined />}
              loading={loading}
            />
          </Card>
        </Col>
        <Col xs={12} sm={8} md={6} lg={4}>
          <Card>
            <Statistic
              title="应用"
              value={dashboard?.totalApplications ?? 0}
              prefix={<GlobalOutlined />}
              loading={loading}
            />
          </Card>
        </Col>
        <Col xs={12} sm={8} md={6} lg={4}>
          <Card>
            <Statistic
              title="菜单"
              value={dashboard?.totalMenus ?? 0}
              prefix={<MenuOutlined />}
              loading={loading}
            />
          </Card>
        </Col>
      </Row>

      <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
        <Col xs={24} lg={12}>
          <Card
            title={
              <span>
                <PartitionOutlined /> Backstage 目录概览
              </span>
            }
          >
            <Row gutter={[16, 16]}>
              <Col span={8}>
                <Statistic
                  title="实体总数"
                  value={backstageSummary?.totalEntities ?? 0}
                  prefix={<DatabaseOutlined />}
                />
              </Col>
              <Col span={8}>
                <Statistic
                  title="Component"
                  value={backstageSummary?.componentCount ?? 0}
                />
              </Col>
              <Col span={8}>
                <Statistic
                  title="API"
                  value={backstageSummary?.apiCount ?? 0}
                  prefix={<ApiOutlined />}
                />
              </Col>
              <Col span={8}>
                <Statistic
                  title="System"
                  value={backstageSummary?.systemCount ?? 0}
                />
              </Col>
              <Col span={8}>
                <Statistic
                  title="Resource"
                  value={backstageSummary?.resourceCount ?? 0}
                />
              </Col>
              <Col span={8}>
                <Statistic
                  title="Domain"
                  value={backstageSummary?.domainCount ?? 0}
                />
              </Col>
            </Row>
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card title="服务状态详情">
            <Table
              loading={loading}
              rowKey="serviceName"
              dataSource={dashboard?.services ?? []}
              columns={serviceColumns}
              pagination={false}
              size="small"
            />
          </Card>
        </Col>
      </Row>
    </div>
  );
}
